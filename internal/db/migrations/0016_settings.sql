-- +goose Up
-- +goose StatementBegin
-- Registry setting bertipe. Nilai disimpan sebagai teks, tipe dan validasi
-- didefinisikan di Go (internal/service/setting.go).
CREATE TABLE settings (
    key        text PRIMARY KEY,
    value      text NOT NULL DEFAULT '',
    updated_by uuid REFERENCES users (id) ON DELETE SET NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- Shortcut dashboard per role.
CREATE TABLE shortcuts (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    role_code  text NOT NULL,
    label      text NOT NULL,
    href       text NOT NULL,
    icon       text NOT NULL DEFAULT '',
    position   integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX shortcuts_role_idx ON shortcuts (role_code, position);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS shortcuts;
DROP TABLE IF EXISTS settings;
-- +goose StatementEnd
