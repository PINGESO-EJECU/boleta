package store

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kamenrader36/boleta/internal/domain"
)

func prepararIdempotenciaPrueba(t *testing.T) (*sql.DB, domain.Boleta, string) {
	t.Helper()

	db := abrirDBPrueba(t)

	var clave, ventaID string

	err := db.QueryRow(`
		SELECT gen_random_uuid()::text, gen_random_uuid()::text
	`).Scan(&clave, &ventaID)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if _, err := db.Exec(`
			DELETE FROM auditoria_boletas
			WHERE boleta_id IN (
			SELECT id FROM boletas
			WHERE venta_id = $1::uuid
		) `, ventaID); err != nil {
			t.Errorf("limpiar auditoría: %v", err)
		}

		if _, err := db.Exec(`
			DELETE FROM claves_idempotencia WHERE clave = $1::uuid
		`, clave); err != nil {
			t.Errorf("limpiar clave: %v", err)
		}

		if _, err := db.Exec(`
			DELETE FROM boletas WHERE venta_id = $1::uuid
		`, ventaID); err != nil {
			t.Errorf("limpiar boletas: %v", err)
		}
	})

	boleta := domain.Boleta{
		VentaID:      ventaID,
		RutComprador: "12345678-5",
		Estado:       "EMITIDA",
		MontoNeto:    10000,
		MontoIVA:     1900,
		MontoTotal:   11900,
		Items: []domain.ItemBoleta{
			{
				ProductoID:     "22222222-2222-4222-8222-222222222222",
				NombreProducto: "Producto Test",
				Cantidad:       1,
				PrecioUnitario: 11900,
				Subtotal:       11900,
			},
		},
	}

	return db, boleta, clave
}

func verificarRegistrosIdempotencia(
	t *testing.T,
	db *sql.DB,
	ventaID string,
	clave string,
	esperado int,
) {
	t.Helper()

	var boletas, claves, auditorias int

	err := db.QueryRow(`
		SELECT
			(SELECT COUNT(*) FROM boletas
			 WHERE venta_id = $1::uuid),
			(SELECT COUNT(*) FROM claves_idempotencia
			 WHERE clave = $2::uuid),
			(SELECT COUNT(*)
			 FROM auditoria_boletas a
			 JOIN boletas b ON b.id = a.boleta_id
			 WHERE b.venta_id = $1::uuid)
	`, ventaID, clave).Scan(
		&boletas,
		&claves,
		&auditorias,
	)

	if err != nil {
		t.Fatal(err)
	}

	if boletas != esperado ||
		claves != esperado ||
		auditorias != esperado {
		t.Fatalf(
			"esperaba %d registros de cada tipo; obtuve boletas=%d, claves=%d, auditorias=%d",
			esperado, boletas, claves, auditorias,
		)
	}

	t.Logf(
		"PostgreSQL: boletas=%d, claves=%d, auditorias=%d",
		boletas, claves, auditorias,
	)
}

func TestPostgresIdempotenciaConcurrente(t *testing.T) {
	db, entrada, clave := prepararIdempotenciaPrueba(t)
	s := NewPostgresBoletaStore(db)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	usuario := "usuario-prueba-1"
	hash := strings.Repeat("a", 64)

	type resultado struct {
		boleta domain.Boleta
		err    error
	}

	resultados := make(chan resultado, 2)
	inicio := make(chan struct{})

	for i := 0; i < 2; i++ {
		go func() {
			<-inicio

			boleta, err := s.CrearIdempotente(
				ctx, entrada, clave, usuario, hash,
			)

			resultados <- resultado{boleta: boleta, err: err}
		}()
	}

	close(inicio)

	primera := <-resultados
	segunda := <-resultados

	if primera.err != nil || segunda.err != nil {
		t.Fatalf("errores concurrentes: %v, %v", primera.err, segunda.err)
	}

	if primera.boleta.ID == "" || primera.boleta.Folio == 0 {
		t.Fatal("la boleta no tiene identificadores válidos")
	}

	if !reflect.DeepEqual(primera.boleta, segunda.boleta) {
		t.Fatalf(
			"las respuestas son diferentes: %+v, %+v",
			primera.boleta, segunda.boleta,
		)
	}

	t.Logf("Primera solicitud: ID=%s, Folio=%d",
		primera.boleta.ID, primera.boleta.Folio)

	t.Logf("Segunda solicitud: ID=%s, Folio=%d",
		segunda.boleta.ID, segunda.boleta.Folio)

	verificarRegistrosIdempotencia(t, db, entrada.VentaID, clave, 1)

	nuevoStore := NewPostgresBoletaStore(db)

	reintento, err := nuevoStore.CrearIdempotente(
		ctx, entrada, clave, usuario, hash,
	)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(primera.boleta, reintento) {
		t.Fatal("el reintento no recuperó la respuesta original")
	}

	t.Log("Reintento recuperado desde PostgreSQL correctamente")

	_, err = s.CrearIdempotente(
		ctx, entrada, clave, usuario, strings.Repeat("b", 64),
	)

	if !errors.Is(err, domain.ErrConflictoIdempotencia) {
		t.Fatalf("esperaba conflicto por hash diferente, obtuve: %v", err)
	}

	t.Log("Clave reutilizada con hash diferente: rechazada")

	_, err = s.CrearIdempotente(
		ctx, entrada, clave, "usuario-prueba-2", hash,
	)

	if !errors.Is(err, domain.ErrConflictoIdempotencia) {
		t.Fatalf("esperaba conflicto por usuario diferente, obtuve: %v", err)
	}

	t.Log("Clave reutilizada por otro usuario: rechazada")

	verificarRegistrosIdempotencia(t, db, entrada.VentaID, clave, 1)
}

func TestPostgresIdempotenciaRollback(t *testing.T) {
	db, entrada, clave := prepararIdempotenciaPrueba(t)
	s := NewPostgresBoletaStore(db)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	usuario := "usuario-prueba-1"

	invalida := entrada
	invalida.Items = append([]domain.ItemBoleta(nil), entrada.Items...)
	invalida.Items = append(invalida.Items, domain.ItemBoleta{
		ProductoID:     "33333333-3333-4333-8333-333333333333",
		NombreProducto: "Producto inválido",
		Cantidad:       0,
		PrecioUnitario: 1000,
		Subtotal:       1000,
	})

	_, err := s.CrearIdempotente(
		ctx, invalida, clave, usuario, strings.Repeat("c", 64),
	)

	if err == nil {
		t.Fatal("se esperaba un error al insertar el ítem inválido")
	}

	t.Logf("Error de inserción esperado: %v", err)

	verificarRegistrosIdempotencia(t, db, entrada.VentaID, clave, 0)

	creada, err := s.CrearIdempotente(
		ctx, entrada, clave, usuario, strings.Repeat("d", 64),
	)

	if err != nil {
		t.Fatalf("no fue posible reintentar después del rollback: %v", err)
	}

	if creada.ID == "" || creada.Folio == 0 {
		t.Fatal("la boleta no tiene identificadores válidos")
	}

	t.Logf("Emisión después del rollback: ID=%s, Folio=%d",
		creada.ID, creada.Folio)

	verificarRegistrosIdempotencia(t, db, entrada.VentaID, clave, 1)
}
