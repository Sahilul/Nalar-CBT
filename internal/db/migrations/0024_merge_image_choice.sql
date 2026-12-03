-- Tipe 15 (pilihan ganda citra) digabung ke tipe 1 (pilihan ganda).
-- Gambar opsi (media_id) dipindah ke teks opsi sebagai tag <img> yang sama
-- dengan sisipan editor, supaya bisa disunting di editor PG.
-- Lihat docs/spec/import-word.md §5.

-- +goose Up
-- +goose StatementBegin
UPDATE questions
SET payload = jsonb_set(
        payload,
        '{options}',
        (
            SELECT coalesce(jsonb_agg(
                (o - 'media_id') || jsonb_build_object(
                    'text',
                    coalesce(o ->> 'text', '') ||
                    CASE WHEN coalesce(o ->> 'media_id', '') <> ''
                         THEN '<img src="/adm/media/' || (o ->> 'media_id') || '/file" alt="" data-media-id="' || (o ->> 'media_id') || '">'
                         ELSE '' END
                ) ORDER BY ord), '[]'::jsonb)
            FROM jsonb_array_elements(payload -> 'options') WITH ORDINALITY AS t (o, ord)
        )
    )
WHERE question_type = 15
  AND jsonb_typeof(payload -> 'options') = 'array';

UPDATE questions SET question_type = 1, updated_at = now() WHERE question_type = 15;

INSERT INTO question_bank_blueprint_limits (bank_id, question_type, max_questions, weight)
SELECT bank_id, 1, max_questions, weight
FROM question_bank_blueprint_limits
WHERE question_type = 15
ON CONFLICT (bank_id, question_type) DO UPDATE
SET max_questions = question_bank_blueprint_limits.max_questions + EXCLUDED.max_questions,
    weight        = question_bank_blueprint_limits.weight + EXCLUDED.weight;

DELETE FROM question_bank_blueprint_limits WHERE question_type = 15;

UPDATE blueprint_items SET question_type = 1 WHERE question_type = 15;
-- +goose StatementEnd

-- +goose Down
-- Penggabungan tidak dapat dibalik: setelah digabung, soal PG bergambar dan
-- bekas PGC tidak bisa dibedakan lagi.
SELECT 1;
