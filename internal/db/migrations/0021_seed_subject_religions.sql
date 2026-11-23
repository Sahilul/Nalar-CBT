-- +goose Up
-- Kaitkan matpel Pendidikan Agama dengan agamanya.
INSERT INTO subject_religions (subject_id, religion_id)
SELECT s.id, r.id
FROM (VALUES
    ('PAI', 'islam'), ('PAKR', 'kristen'), ('PAKA', 'katolik'),
    ('PAH', 'hindu'), ('PAB', 'buddha'), ('PAKH', 'konghucu')
) AS m(subject_code, religion_code)
JOIN subjects s ON s.code = m.subject_code
JOIN religions r ON r.code = m.religion_code
ON CONFLICT DO NOTHING;

-- +goose Down
SELECT 1;
