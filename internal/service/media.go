package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/db/gen"
	"nalar/internal/storage"
)

// Batas ukuran dan MIME media library.
const (
	MaxImageBytes = 10 << 20  // 10 MB
	MaxAudioBytes = 50 << 20  // 50 MB
	MaxVideoBytes = 200 << 20 // 200 MB
	MaxDocBytes   = 20 << 20  // 20 MB
)

// ErrMediaTooLarge menandai file melebihi batas ukuran.
var ErrMediaTooLarge = errors.New("ukuran file melebihi batas")

// ErrMediaType menandai MIME tidak diizinkan.
var ErrMediaType = errors.New("tipe file tidak diizinkan")

// ErrFolderNotEmpty menandai folder yang masih berisi media.
var ErrFolderNotEmpty = errors.New("folder masih berisi media")

// MediaFolder adalah satu folder media library.
type MediaFolder struct {
	ID       uuid.UUID
	ParentID string
	Name     string
}

// Media adalah satu file media.
type Media struct {
	ID           uuid.UUID
	FolderID     string
	Name         string
	StorageKey   string
	Mime         string
	SizeBytes    int64
	Kind         string
	UploaderName string
	Trashed      bool
	CreatedAt    string
}

// MediaFilter adalah filter daftar media.
type MediaFilter struct {
	FolderID string
	Q        string
	// Trashed nil = semua, true = hanya tempat sampah, false = hanya aktif.
	Trashed *bool
	// Kind membatasi jenis (image, audio, video); kosong = semua.
	Kind string
	// HideAnswers menyembunyikan unggahan jawaban peserta.
	HideAnswers bool
	Page        int
	PerPage     int
}

// MediaService mengelola folder dan file media library.
type MediaService struct {
	q     *gen.Queries
	pool  *pgxpool.Pool
	store storage.Storage
}

// NewMediaService membuat MediaService.
func NewMediaService(pool *pgxpool.Pool, store storage.Storage) *MediaService {
	return &MediaService{q: gen.New(pool), pool: pool, store: store}
}

// Folders mengembalikan semua folder.
func (s *MediaService) Folders(ctx context.Context) ([]MediaFolder, error) {
	rows, err := s.q.ListMediaFolders(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]MediaFolder, 0, len(rows))
	for _, r := range rows {
		out = append(out, MediaFolder{ID: r.ID, ParentID: uuidString(r.ParentID), Name: r.Name})
	}
	return out, nil
}

// CreateFolder membuat folder baru.
func (s *MediaService) CreateFolder(ctx context.Context, parentID, name string) (uuid.UUID, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return uuid.Nil, fmt.Errorf("%w: nama folder wajib diisi", ErrValidation)
	}
	pid, err := optionalUUID(parentID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: folder induk tidak valid", ErrValidation)
	}
	f, err := s.q.CreateMediaFolder(ctx, gen.CreateMediaFolderParams{ParentID: nullableUUIDFrom(pid), Name: name})
	if err != nil {
		return uuid.Nil, err
	}
	return f.ID, nil
}

// UpdateFolder mengubah nama/induk folder.
func (s *MediaService) UpdateFolder(ctx context.Context, id uuid.UUID, parentID, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("%w: nama folder wajib diisi", ErrValidation)
	}
	pid, err := optionalUUID(parentID)
	if err != nil {
		return fmt.Errorf("%w: folder induk tidak valid", ErrValidation)
	}
	if pid == id {
		return fmt.Errorf("%w: folder tidak boleh menjadi induk dirinya", ErrValidation)
	}
	return s.q.UpdateMediaFolder(ctx, gen.UpdateMediaFolderParams{
		ID: id, ParentID: nullableUUIDFrom(pid), Name: name,
	})
}

// DeleteFolders menghapus folder (ditolak bila masih berisi media).
func (s *MediaService) DeleteFolders(ctx context.Context, ids []uuid.UUID) error {
	for _, id := range ids {
		n, err := s.q.CountMediaInFolder(ctx, nullableUUIDFrom(id))
		if err != nil {
			return err
		}
		if n > 0 {
			return ErrFolderNotEmpty
		}
	}
	return s.q.DeleteMediaFolders(ctx, ids)
}

// List mengembalikan media sesuai filter.
func (s *MediaService) List(ctx context.Context, f MediaFilter) ([]Media, int64, error) {
	page, perPage := normPage(f.Page, f.PerPage)
	folderID, err := optionalUUID(f.FolderID)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: folder tidak valid", ErrValidation)
	}
	trashed := pgtype.Bool{}
	if f.Trashed != nil {
		trashed = pgtype.Bool{Bool: *f.Trashed, Valid: true}
	}
	kind := pgtype.Text{String: f.Kind, Valid: f.Kind != ""}
	total, err := s.q.CountMedias(ctx, gen.CountMediasParams{
		Column1: folderID, Column2: strings.TrimSpace(f.Q), Trashed: trashed,
		Kind: kind, HideAnswers: f.HideAnswers,
	})
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.q.ListMedias(ctx, gen.ListMediasParams{
		Column1:     folderID,
		Column2:     strings.TrimSpace(f.Q),
		Limit:       int32(perPage),              //nolint:gosec
		Offset:      int32((page - 1) * perPage), //nolint:gosec
		Trashed:     trashed,
		Kind:        kind,
		HideAnswers: f.HideAnswers,
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Media, 0, len(rows))
	for _, r := range rows {
		out = append(out, mediaFromListRow(r))
	}
	return out, total, nil
}

// Get mengambil satu media.
func (s *MediaService) Get(ctx context.Context, id uuid.UUID) (*Media, error) {
	r, err := s.q.GetMedia(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	m := mediaFromGetRow(r)
	return &m, nil
}

// Upload menyimpan file ke storage dan mencatatnya di database. MIME
// ditentukan dari isi berkas (DetectMedia); hint dari pemanggil hanya
// dipakai untuk menolak jenis yang berbeda (mis. diminta audio, isinya gambar).
func (s *MediaService) Upload(ctx context.Context, folderID, name, hint string, r io.Reader, size int64, uploadedBy uuid.UUID) (uuid.UUID, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return uuid.Nil, fmt.Errorf("%w: nama file wajib diisi", ErrValidation)
	}
	mime, r, err := sniffMedia(r, name)
	if err != nil {
		return uuid.Nil, err
	}
	if want, _, ok := strings.Cut(hint, "/"); ok && (want == "image" || want == "audio" || want == "video") && want != mediaKinds[mime] {
		return uuid.Nil, ErrMediaType
	}
	kind, limit, err := classifyMedia(mime)
	if err != nil {
		return uuid.Nil, err
	}
	if size > limit {
		return uuid.Nil, ErrMediaTooLarge
	}
	fid, err := optionalUUID(folderID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: folder tidak valid", ErrValidation)
	}
	key := mediaStorageKey(mime)
	if err := s.store.Put(ctx, key, r, size, mime); err != nil {
		return uuid.Nil, err
	}
	row, err := s.q.CreateMedia(ctx, gen.CreateMediaParams{
		FolderID:   nullableUUIDFrom(fid),
		Name:       name,
		StorageKey: key,
		Mime:       mime,
		SizeBytes:  size,
		Kind:       kind,
		UploadedBy: nullableUUIDFrom(uploadedBy),
	})
	if err != nil {
		_ = s.store.Delete(ctx, key)
		return uuid.Nil, err
	}
	return row.ID, nil
}

// Open membuka isi file media.
func (s *MediaService) Open(ctx context.Context, id uuid.UUID) (io.ReadCloser, *Media, error) {
	m, err := s.Get(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	rc, err := s.store.Get(ctx, m.StorageKey)
	if err != nil {
		return nil, nil, err
	}
	return rc, m, nil
}

// Update mengubah folder/nama media.
func (s *MediaService) Update(ctx context.Context, id uuid.UUID, folderID, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("%w: nama file wajib diisi", ErrValidation)
	}
	fid, err := optionalUUID(folderID)
	if err != nil {
		return fmt.Errorf("%w: folder tidak valid", ErrValidation)
	}
	return s.q.UpdateMedia(ctx, gen.UpdateMediaParams{ID: id, FolderID: nullableUUIDFrom(fid), Name: name})
}

// Trash memindahkan media ke tempat sampah.
func (s *MediaService) Trash(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	return s.q.TrashMedias(ctx, ids)
}

// Restore mengembalikan media dari tempat sampah.
func (s *MediaService) Restore(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	return s.q.RestoreMedias(ctx, ids)
}

// Delete menghapus permanen media beserta file di storage.
func (s *MediaService) Delete(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	keys, err := s.q.DeleteMedias(ctx, ids)
	if err != nil {
		return err
	}
	for _, k := range keys {
		_ = s.store.Delete(ctx, k)
	}
	return nil
}

// EmptyTrash menghapus permanen semua isi tempat sampah.
func (s *MediaService) EmptyTrash(ctx context.Context) (int, error) {
	keys, err := s.q.EmptyTrash(ctx)
	if err != nil {
		return 0, err
	}
	for _, k := range keys {
		_ = s.store.Delete(ctx, k)
	}
	return len(keys), nil
}

// mediaKinds adalah MIME yang boleh disimpan dan disajikan inline, beserta
// jenisnya. SVG, HTML, dan dokumen tidak termasuk: berkas seperti itu bisa
// menjalankan script bila dibuka langsung dari alamat media.
var mediaKinds = map[string]string{
	"image/png":  "image",
	"image/jpeg": "image",
	"image/gif":  "image",
	"image/webp": "image",
	"image/bmp":  "image", // gambar dari berkas Word lama
	"audio/mpeg": "audio",
	"audio/wav":  "audio",
	"audio/ogg":  "audio",
	"audio/mp4":  "audio",
	"audio/aac":  "audio",
	"audio/webm": "audio",
	"video/mp4":  "video",
	"video/webm": "video",
	"video/ogg":  "video",
}

// InlineMediaMime melaporkan apakah MIME tersimpan aman disajikan inline.
func InlineMediaMime(mime string) bool {
	_, ok := mediaKinds[mime]
	return ok
}

// DetectMedia menentukan MIME berkas dari isinya (head: minimal 512 byte
// pertama bila ada) dan ekstensi nama berkas. Header Content-Type dari klien
// tidak dipakai. Tipe di luar mediaKinds ditolak dengan ErrMediaType.
func DetectMedia(head []byte, name string) (string, error) {
	ext := strings.ToLower(path.Ext(name))
	sniff := http.DetectContentType(head)
	switch sniff {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/bmp", "audio/mpeg":
		return sniff, nil
	case "audio/wave":
		return "audio/wav", nil
	case "application/ogg":
		if ext == ".ogv" {
			return "video/ogg", nil
		}
		return "audio/ogg", nil
	case "video/mp4":
		if ext == ".m4a" {
			return "audio/mp4", nil
		}
		return "video/mp4", nil
	case "video/webm":
		if ext == ".weba" {
			return "audio/webm", nil
		}
		return "video/webm", nil
	case "application/octet-stream":
		// MP3 tanpa tag ID3, AAC ADTS, dan M4A ber-brand "M4A " tidak
		// dikenali DetectContentType; cocokkan tanda tangan dengan ekstensi.
		frameSync := len(head) >= 2 && head[0] == 0xFF && head[1]&0xE0 == 0xE0
		switch {
		case frameSync && ext == ".mp3":
			return "audio/mpeg", nil
		case frameSync && ext == ".aac":
			return "audio/aac", nil
		case ext == ".m4a" && len(head) >= 8 && string(head[4:8]) == "ftyp":
			return "audio/mp4", nil
		}
	}
	return "", ErrMediaType
}

// classifyMedia menentukan kind dan batas ukuran dari MIME.
func classifyMedia(mime string) (string, int64, error) {
	switch mediaKinds[mime] {
	case "image":
		return "image", MaxImageBytes, nil
	case "audio":
		return "audio", MaxAudioBytes, nil
	case "video":
		return "video", MaxVideoBytes, nil
	}
	return "", 0, ErrMediaType
}

// mediaStorageKey membuat key storage baru; ekstensi diturunkan dari MIME,
// bukan dari nama berkas kiriman.
func mediaStorageKey(mime string) string {
	ext := ""
	if _, sub, ok := strings.Cut(mime, "/"); ok {
		ext = "." + map[string]string{"jpeg": "jpg", "mpeg": "mp3"}[sub]
		if ext == "." {
			ext = "." + sub
		}
	}
	return "media/" + uuid.NewString() + ext
}

// sniffMedia membaca awal r untuk DetectMedia lalu mengembalikan reader yang
// tetap berisi seluruh isi berkas.
func sniffMedia(r io.Reader, name string) (string, io.Reader, error) {
	head := make([]byte, 512)
	n, err := io.ReadFull(r, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", nil, err
	}
	head = head[:n]
	mime, err := DetectMedia(head, name)
	if err != nil {
		return "", nil, err
	}
	return mime, io.MultiReader(bytes.NewReader(head), r), nil
}

func mediaFromListRow(r gen.ListMediasRow) Media {
	return Media{
		ID:           r.ID,
		FolderID:     uuidString(r.FolderID),
		Name:         r.Name,
		StorageKey:   r.StorageKey,
		Mime:         r.Mime,
		SizeBytes:    r.SizeBytes,
		Kind:         r.Kind,
		UploaderName: r.UploaderName,
		Trashed:      r.DeletedAt.Valid,
		CreatedAt:    r.CreatedAt.Format("2006-01-02 15:04"),
	}
}

func mediaFromGetRow(r gen.GetMediaRow) Media {
	return Media{
		ID:           r.ID,
		FolderID:     uuidString(r.FolderID),
		Name:         r.Name,
		StorageKey:   r.StorageKey,
		Mime:         r.Mime,
		SizeBytes:    r.SizeBytes,
		Kind:         r.Kind,
		UploaderName: r.UploaderName,
		Trashed:      r.DeletedAt.Valid,
		CreatedAt:    r.CreatedAt.Format("2006-01-02 15:04"),
	}
}

// nullableUUIDFrom membungkus uuid.UUID menjadi pgtype.UUID (uuid.Nil → NULL).
func nullableUUIDFrom(id uuid.UUID) pgtype.UUID {
	if id == uuid.Nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: id, Valid: true}
}

// uuidString mengubah pgtype.UUID menjadi string (kosong bila NULL).
func uuidString(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	return uuid.UUID(u.Bytes).String()
}
