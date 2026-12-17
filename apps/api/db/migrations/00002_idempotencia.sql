-- +goose Up
ALTER TABLE claves_idempotencia
    ADD COLUMN solicitud_hash TEXT NOT NULL
        CHECK (solicitud_hash ~ '^[0-9a-f]{64}$'),
    ADD COLUMN usuario_id TEXT NOT NULL
        CHECK (btrim(usuario_id) <> '');

-- +goose Down
ALTER TABLE claves_idempotencia
    DROP COLUMN usuario_id,
    DROP COLUMN solicitud_hash;