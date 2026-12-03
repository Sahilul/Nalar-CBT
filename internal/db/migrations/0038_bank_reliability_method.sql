-- Reliabilitas bank kini dihitung dengan KR-20 (butir benar/salah) atau
-- Cronbach alpha (ada butir bernilai sebagian/uraian). Kolom ini mencatat
-- rumus yang dipakai. Kosong = angka lama (rumus KR-21 yang keliru); hitung
-- ulang analisis untuk memperbaruinya.

-- +goose Up
ALTER TABLE bank_statistics ADD COLUMN reliability_method text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE bank_statistics DROP COLUMN reliability_method;
