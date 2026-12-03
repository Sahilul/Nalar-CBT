-- Alamat area admin pindah dari /adm ke /dapur (paths.Admin). Gambar yang
-- disisipkan editor tersimpan sebagai /adm/media/<id>/file di HTML soal dan
-- referensi; alamatnya diganti. Alamat lama tetap diteruskan oleh server
-- (/adm/media/:id/file) untuk berkas cadangan lama.

-- +goose Up
-- +goose StatementBegin
UPDATE questions
SET payload    = replace(payload::text, '/adm/media/', '/dapur/media/')::jsonb,
    answer_key = replace(answer_key::text, '/adm/media/', '/dapur/media/')::jsonb
WHERE payload::text LIKE '%/adm/media/%' OR answer_key::text LIKE '%/adm/media/%';

UPDATE supports
SET content = replace(content, '/adm/media/', '/dapur/media/')
WHERE content LIKE '%/adm/media/%';

UPDATE settings
SET value = replace(value, '/adm/media/', '/dapur/media/')
WHERE value LIKE '%/adm/media/%';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
UPDATE questions
SET payload    = replace(payload::text, '/dapur/media/', '/adm/media/')::jsonb,
    answer_key = replace(answer_key::text, '/dapur/media/', '/adm/media/')::jsonb
WHERE payload::text LIKE '%/dapur/media/%' OR answer_key::text LIKE '%/dapur/media/%';

UPDATE supports
SET content = replace(content, '/dapur/media/', '/adm/media/')
WHERE content LIKE '%/dapur/media/%';

UPDATE settings
SET value = replace(value, '/dapur/media/', '/adm/media/')
WHERE value LIKE '%/dapur/media/%';
-- +goose StatementEnd
