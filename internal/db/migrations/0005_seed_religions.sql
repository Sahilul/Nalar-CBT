-- +goose Up
INSERT INTO religions (code, name) VALUES
    ('islam', 'Islam'),
    ('kristen', 'Kristen'),
    ('katolik', 'Katolik'),
    ('hindu', 'Hindu'),
    ('buddha', 'Buddha'),
    ('konghucu', 'Konghucu'),
    ('lainnya', 'Lainnya')
ON CONFLICT (code) DO NOTHING;

-- +goose Down
DELETE FROM religions WHERE code IN ('islam','kristen','katolik','hindu','buddha','konghucu','lainnya');
