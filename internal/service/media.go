package service

import (
	"context"
	"errors"
	"fmt"
	"io"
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
	Page    int
	PerPage int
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
	total, err := s.q.CountMedias(ctx, gen.CountMediasParams{
		Column1: folderID, Column2: strings.TrimSpace(f.Q), Trashed: trashed,
	})
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.q.ListMedias(ctx, gen.ListMediasParams{
		Column1: folderID,
		Column2: strings.TrimSpace(f.Q),
		Limit:   int32(perPage),              //nolint:gosec
		Offset:  int32((page - 1) * perPage), //nolint:gosec
		Trashed: trashed,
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

// Upload menyimpan file ke storage dan mencatatnya di database.
func (s *MediaService) Upload(ctx context.Context, folderID, name, mime string, r io.Reader, size int64, uploadedBy uuid.UUID) (uuid.UUID, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return uuid.Nil, fmt.Errorf("%w: nama file wajib diisi", ErrValidation)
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
	ext := strings.ToLower(path.Ext(name))
	key := fmt.Sprintf("media/%s%s", uuid.NewString(), ext)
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

// classifyMedia menentukan kind dan batas ukuran dari MIME.
func classifyMedia(mime string) (string, int64, error) {
	switch {
	case strings.HasPrefix(mime, "image/"):
		return "image", MaxImageBytes, nil
	case strings.HasPrefix(mime, "audio/"):
		return "audio", MaxAudioBytes, nil
	case strings.HasPrefix(mime, "video/"):
		return "video", MaxVideoBytes, nil
	case mime == "application/pdf",
		mime == "application/msword",
		mime == "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		mime == "application/vnd.ms-excel",
		mime == "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		mime == "text/plain":
		return "document", MaxDocBytes, nil
	}
	return "", 0, ErrMediaType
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
