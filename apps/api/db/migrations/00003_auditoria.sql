-- +goose Up
CREATE TABLE auditoria_boletas (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    boleta_id UUID NOT NULL REFERENCES boletas(id),
    usuario_id TEXT NOT NULL CHECK (btrim(usuario_id) <> ''),
    operacion VARCHAR(20) NOT NULL
        CHECK (operacion IN ('EMITIR', 'ANULAR')),
    estado_anterior VARCHAR(20),
    estado_nuevo VARCHAR(20) NOT NULL,
    fecha TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_auditoria_boletas_boleta_id
    ON auditoria_boletas (boleta_id);

-- +goose Down
DROP TABLE auditoria_boletas;