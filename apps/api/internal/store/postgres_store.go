package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/kamenrader36/boleta/internal/domain"
)

type PostgresBoletaStore struct {
	db *sql.DB
}

type consultorSQL interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func NewPostgresBoletaStore(db *sql.DB) *PostgresBoletaStore {
	return &PostgresBoletaStore{db: db}
}

func (s *PostgresBoletaStore) Listar(ctx context.Context, estado string, folio int64) ([]domain.Boleta, error) {
	query := `
        SELECT id::text, folio, venta_id::text, COALESCE(rut_comprador, ''), estado,
               monto_neto, monto_iva, monto_total, fecha_emision, fecha_anulacion, motivo_anulacion
        FROM boletas
        WHERE ($1::text = '' OR estado = $1)
          AND ($2::bigint = 0 OR folio = $2)
        ORDER BY folio DESC`

	rows, err := s.db.QueryContext(ctx, query, estado, folio)
	if err != nil {
		return nil, fmt.Errorf("listar boletas: %w", err)
	}
	defer func() { _ = rows.Close() }()

	boletas := make([]domain.Boleta, 0)
	for rows.Next() {
		b, err := escanearBoleta(rows)
		if err != nil {
			return nil, fmt.Errorf("escanear boleta: %w", err)
		}
		boletas = append(boletas, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterar boletas: %w", err)
	}

	for i := range boletas {
		items, err := s.listarItems(ctx, boletas[i].ID)
		if err != nil {
			return nil, err
		}
		boletas[i].Items = items
	}

	return boletas, nil
}

func (s *PostgresBoletaStore) ObtenerPorID(ctx context.Context, id string) (domain.Boleta, error) {
	return s.obtenerPorIDConConsultor(ctx, s.db, id)
}

func (s *PostgresBoletaStore) obtenerPorIDConConsultor(ctx context.Context, consultor consultorSQL, id string) (domain.Boleta, error) {
	query := `
		SELECT id::text, folio, venta_id::text, COALESCE(rut_comprador, ''), estado,
		       monto_neto, monto_iva, monto_total, fecha_emision, fecha_anulacion, motivo_anulacion
		FROM boletas
		WHERE id = $1::uuid`

	b, err := escanearBoleta(consultor.QueryRowContext(ctx, query, id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Boleta{}, domain.ErrNoEncontrada
		}
		return domain.Boleta{}, fmt.Errorf("obtener boleta %s: %w", id, err)
	}

	items, err := s.listarItemsConConsultor(ctx, consultor, b.ID)
	if err != nil {
		return domain.Boleta{}, err
	}

	b.Items = items

	return b, nil
}

func (s *PostgresBoletaStore) Crear(ctx context.Context, boleta domain.Boleta) (domain.Boleta, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Boleta{}, fmt.Errorf("iniciar transacción: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	creada, err := s.crearEnTransaccion(ctx, tx, boleta)
	if err != nil {
		return domain.Boleta{}, err
	}

	if err := tx.Commit(); err != nil {
		return domain.Boleta{}, fmt.Errorf("confirmar transacción: %w", err)
	}

	return creada, nil
}

func (s *PostgresBoletaStore) crearEnTransaccion(ctx context.Context, tx *sql.Tx, boleta domain.Boleta) (domain.Boleta, error) {
	var fechaEmision time.Time

	err := tx.QueryRowContext(ctx, `
		INSERT INTO boletas (id, venta_id, rut_comprador, estado, monto_neto, monto_iva, monto_total)
		VALUES (
			COALESCE(NULLIF($1, '')::uuid, gen_random_uuid()),
			$2::uuid,
			NULLIF($3, ''),
			COALESCE(NULLIF($4, ''), 'EMITIDA'),
			$5, $6, $7
		)
		RETURNING id::text, folio, estado, fecha_emision`,
		boleta.ID,
		boleta.VentaID,
		boleta.RutComprador,
		boleta.Estado,
		boleta.MontoNeto,
		boleta.MontoIVA,
		boleta.MontoTotal,
	).Scan(&boleta.ID, &boleta.Folio, &boleta.Estado, &fechaEmision)

	if err != nil {
		return domain.Boleta{}, fmt.Errorf("insertar boleta: %w", err)
	}

	boleta.FechaEmision = fechaEmision.Format(time.RFC3339)

	for _, item := range boleta.Items {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO boleta_items (boleta_id, producto_id, nombre_producto, cantidad, precio_unitario, subtotal)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6)`,
			boleta.ID,
			item.ProductoID,
			item.NombreProducto,
			item.Cantidad,
			item.PrecioUnitario,
			item.Subtotal,
		)

		if err != nil {
			return domain.Boleta{}, fmt.Errorf("insertar item de boleta: %w", err)
		}
	}

	return boleta, nil
}

func (s *PostgresBoletaStore) Anular(ctx context.Context, id, motivo, fechaAnulacion, usuarioID string) (domain.Boleta, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Boleta{}, fmt.Errorf("iniciar transacción anulación: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	anulada, err := s.anularEnTransaccion(ctx, tx, id, motivo, fechaAnulacion)
	if err != nil {
		return domain.Boleta{}, err
	}

	err = registrarAuditoria(
		ctx,
		tx,
		anulada.ID,
		usuarioID,
		"ANULAR",
		"EMITIDA",
		anulada.Estado,
	)
	if err != nil {
		return domain.Boleta{}, err
	}

	if err := tx.Commit(); err != nil {
		return domain.Boleta{}, fmt.Errorf("confirmar anulación: %w", err)
	}

	return anulada, nil
}

func (s *PostgresBoletaStore) anularEnTransaccion(ctx context.Context, tx *sql.Tx, id, motivo, fechaAnulacion string) (domain.Boleta, error) {
	var estadoActual string

	err := tx.QueryRowContext(ctx, `
		SELECT estado
		FROM boletas
		WHERE id = $1::uuid
		FOR UPDATE`,
		id,
	).Scan(&estadoActual)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Boleta{}, domain.ErrNoEncontrada
		}
		return domain.Boleta{}, fmt.Errorf("consultar estado de boleta: %w", err)
	}

	if estadoActual == "ANULADA" {
		return domain.Boleta{}, domain.ErrYaAnulada
	}

	_, err = tx.ExecContext(ctx, `
		UPDATE boletas
		SET estado = 'ANULADA',
		    motivo_anulacion = $2,
		    fecha_anulacion = COALESCE(NULLIF($3, '')::timestamptz, NOW())
		WHERE id = $1::uuid`,
		id, motivo, fechaAnulacion,
	)

	if err != nil {
		return domain.Boleta{}, fmt.Errorf("actualizar anulación: %w", err)
	}

	return s.obtenerPorIDConConsultor(ctx, tx, id)
}

func (s *PostgresBoletaStore) listarItems(ctx context.Context, boletaID string) ([]domain.ItemBoleta, error) {
	return s.listarItemsConConsultor(ctx, s.db, boletaID)
}

func (s *PostgresBoletaStore) listarItemsConConsultor(ctx context.Context, consultor consultorSQL, boletaID string) ([]domain.ItemBoleta, error) {
	rows, err := consultor.QueryContext(ctx, `
		SELECT producto_id::text, nombre_producto, cantidad, precio_unitario, subtotal
		FROM boleta_items
		WHERE boleta_id = $1::uuid`,
		boletaID,
	)

	if err != nil {
		return nil, fmt.Errorf("listar items de boleta %s: %w", boletaID, err)
	}
	defer func() { _ = rows.Close() }()

	items := make([]domain.ItemBoleta, 0)

	for rows.Next() {
		var it domain.ItemBoleta

		if err := rows.Scan(
			&it.ProductoID,
			&it.NombreProducto,
			&it.Cantidad,
			&it.PrecioUnitario,
			&it.Subtotal,
		); err != nil {
			return nil, fmt.Errorf("escanear item: %w", err)
		}

		items = append(items, it)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterar items: %w", err)
	}

	return items, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func escanearBoleta(row scanner) (domain.Boleta, error) {
	var b domain.Boleta
	var fechaEmision time.Time
	var fechaAnul sql.NullTime
	var motivoAnul sql.NullString

	err := row.Scan(
		&b.ID,
		&b.Folio,
		&b.VentaID,
		&b.RutComprador,
		&b.Estado,
		&b.MontoNeto,
		&b.MontoIVA,
		&b.MontoTotal,
		&fechaEmision,
		&fechaAnul,
		&motivoAnul,
	)
	if err != nil {
		return domain.Boleta{}, err
	}

	b.FechaEmision = fechaEmision.Format(time.RFC3339)
	if fechaAnul.Valid {
		f := fechaAnul.Time.Format(time.RFC3339)
		b.FechaAnulacion = &f
	}
	if motivoAnul.Valid {
		m := motivoAnul.String
		b.MotivoAnulacion = &m
	}
	return b, nil
}
