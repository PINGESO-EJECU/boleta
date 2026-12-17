package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/kamenrader36/boleta/internal/domain"
)

func (s *PostgresBoletaStore) CrearIdempotente(
	ctx context.Context,
	boleta domain.Boleta,
	clave string,
	usuarioID string,
	solicitudHash string,
) (domain.Boleta, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelReadCommitted,
	})
	if err != nil {
		return domain.Boleta{}, fmt.Errorf("iniciar transacción: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	resultado, err := tx.ExecContext(ctx, `
		INSERT INTO claves_idempotencia (
			clave, operacion, estado_http, respuesta_json,
			solicitud_hash, usuario_id
		)
		VALUES ($1::uuid, 'EMITIR', 201, '{}'::jsonb, $2, $3)
		ON CONFLICT (clave) DO NOTHING`,
		clave, solicitudHash, usuarioID,
	)
	if err != nil {
		return domain.Boleta{}, fmt.Errorf("reservar clave de idempotencia: %w", err)
	}

	filas, err := resultado.RowsAffected()
	if err != nil {
		return domain.Boleta{}, fmt.Errorf("comprobar clave de idempotencia: %w", err)
	}

	if filas == 0 {
		var operacion, hashGuardado, usuarioGuardado string
		var respuestaJSON []byte

		err := tx.QueryRowContext(ctx, `
			SELECT operacion, solicitud_hash, usuario_id, respuesta_json
			FROM claves_idempotencia
			WHERE clave = $1::uuid`,
			clave,
		).Scan(&operacion, &hashGuardado, &usuarioGuardado, &respuestaJSON)

		if err != nil {
			return domain.Boleta{}, fmt.Errorf("recuperar respuesta idempotente: %w", err)
		}

		if operacion != "EMITIR" ||
			hashGuardado != solicitudHash ||
			usuarioGuardado != usuarioID {
			return domain.Boleta{}, domain.ErrConflictoIdempotencia
		}

		var guardada domain.Boleta

		if err := json.Unmarshal(respuestaJSON, &guardada); err != nil {
			return domain.Boleta{}, fmt.Errorf("decodificar respuesta idempotente: %w", err)
		}

		if err := tx.Commit(); err != nil {
			return domain.Boleta{}, fmt.Errorf("confirmar transacción: %w", err)
		}

		return guardada, nil
	}

	creada, err := s.crearEnTransaccion(ctx, tx, boleta)
	if err != nil {
		return domain.Boleta{}, err
	}

	err = registrarAuditoria(
		ctx,
		tx,
		creada.ID,
		usuarioID,
		"EMITIR",
		"",
		creada.Estado,
	)
	if err != nil {
		return domain.Boleta{}, err
	}

	respuestaJSON, err := json.Marshal(creada)
	if err != nil {
		return domain.Boleta{}, fmt.Errorf("codificar respuesta idempotente: %w", err)
	}

	_, err = tx.ExecContext(ctx, `
		UPDATE claves_idempotencia
		SET respuesta_json = $2::jsonb
		WHERE clave = $1::uuid`,
		clave, string(respuestaJSON),
	)
	if err != nil {
		return domain.Boleta{}, fmt.Errorf("guardar respuesta idempotente: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return domain.Boleta{}, fmt.Errorf("confirmar transacción: %w", err)
	}

	return creada, nil
}
