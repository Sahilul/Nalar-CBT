-- Dibuat otomatis saat volume Postgres dev pertama kali diinisialisasi.
-- DB utama `nalar` dibuat oleh POSTGRES_DB; di sini tambahkan DB test.
CREATE DATABASE nalar_test OWNER nalar;
