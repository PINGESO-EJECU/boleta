package store

import (
	"context"
	"database/sql"
	"fmt"
)

func registrarAuditoria(
	ctx context.Context,
	tx *sql.Tx,
	boletaID string,
	usuarioID string,
	operacion string,
	estadoAnterior string,
	estadoNuevo string,
) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO auditoria_boletas (
			boleta_id,
			usuario_id,
			operacion,
			estado_anterior,
			estado_nuevo
		)
		VALUES (
			$1::uuid,
			$2,
			$3,
			NULLIF($4, ''),
			$5
		)`,
		boletaID,
		usuarioID,
		operacion,
		estadoAnterior,
		estadoNuevo,
	)

	if err != nil {
		return fmt.Errorf("registrar auditoría: %w", err)
	}

	return nil
}
