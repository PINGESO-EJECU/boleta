package store

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/kamenrader36/boleta/internal/domain"
)

func abrirDBPrueba(t *testing.T) *sql.DB {
	t.Helper()

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL no definida; omitiendo test de integración de PostgresBoletaStore")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("error abriendo conexión a Postgres: %v", err)
	}

	t.Cleanup(func() { _ = db.Close() })

	if err := db.Ping(); err != nil {
		t.Fatalf("error haciendo ping a Postgres: %v", err)
	}

	return db
}

func TestPostgresBoletaStore_FlujoCompleto(t *testing.T) {
	db := abrirDBPrueba(t)
	s := NewPostgresBoletaStore(db)
	ctx := context.Background()

	entrada := domain.Boleta{
		VentaID:      "11111111-1111-4111-8111-111111111111",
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

	// 1. Crear
	creada, err := s.Crear(ctx, entrada)
	if err != nil {
		t.Fatalf("Crear() error inesperado: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(`
			DELETE FROM auditoria_boletas
			WHERE boleta_id = $1::uuid
		`, creada.ID); err != nil {
			t.Errorf("limpiar auditoría: %v", err)
		}

		if _, err := db.Exec(`
			DELETE FROM boletas
			WHERE id = $1::uuid
		`, creada.ID); err != nil {
			t.Errorf("limpiar boleta: %v", err)
		}
	})

	if creada.ID == "" || creada.Folio == 0 || creada.FechaEmision == "" {
		t.Fatalf("Crear() devolvió campos vacíos: %+v", creada)
	}

	// 2. ObtenerPorID
	obtenida, err := s.ObtenerPorID(ctx, creada.ID)
	if err != nil {
		t.Fatalf("ObtenerPorID() error inesperado: %v", err)
	}
	if obtenida.Folio != creada.Folio || len(obtenida.Items) != 1 {
		t.Fatalf("ObtenerPorID() datos inconsistentes: %+v", obtenida)
	}

	// ObtenerPorID inexistente
	_, err = s.ObtenerPorID(ctx, "99999999-9999-4999-8999-999999999999")
	if !errors.Is(err, domain.ErrNoEncontrada) {
		t.Fatalf("esperaba ErrNoEncontrada, obtuve: %v", err)
	}

	// 3. Listar (sin filtro y con filtro)
	todas, err := s.Listar(ctx, "", 0)
	if err != nil || len(todas) == 0 {
		t.Fatalf("Listar('') falló o vacío: len=%d err=%v", len(todas), err)
	}
	emitidas, err := s.Listar(ctx, "EMITIDA", 0)
	if err != nil || len(emitidas) == 0 {
		t.Fatalf("Listar('EMITIDA') falló o vacío: len=%d err=%v", len(emitidas), err)
	}

	porFolio, err := s.Listar(ctx, "", creada.Folio)

	if err != nil {
		t.Fatalf("error buscando por folio: %v", err)
	}

	if len(porFolio) != 1 || porFolio[0].ID != creada.ID {
		t.Fatalf("resultado incorrecto al buscar por folio: %+v", porFolio)
	}

	combinadas, err := s.Listar(ctx, "EMITIDA", creada.Folio)

	if err != nil || len(combinadas) != 1 || combinadas[0].ID != creada.ID {
		t.Fatalf("error aplicando ambos filtros: %v", err)
	}

	sinCoincidencias, err := s.Listar(ctx, "ANULADA", creada.Folio)

	if err != nil || len(sinCoincidencias) != 0 {
		t.Fatal("la boleta emitida no debe aparecer como anulada")
	}

	// 4. Anular
	anulada, err := s.Anular(ctx, creada.ID, "Error en cobro", "", "usuario-prueba")
	if err != nil {
		t.Fatalf("Anular() error inesperado: %v", err)
	}
	if anulada.Estado != "ANULADA" || anulada.MotivoAnulacion == nil || *anulada.MotivoAnulacion != "Error en cobro" {
		t.Fatalf("Anular() estado inválido: %+v", anulada)
	}

	// Anular por segunda vez -> ErrYaAnulada
	_, err = s.Anular(ctx, creada.ID, "Duplicada", "", "usuario-prueba")
	if !errors.Is(err, domain.ErrYaAnulada) {
		t.Fatalf("esperaba ErrYaAnulada, obtuve: %v", err)
	}

	var cantidad int

	err = db.QueryRow(`
		SELECT COUNT(*)
		FROM auditoria_boletas
		WHERE boleta_id = $1::uuid
	`, creada.ID).Scan(&cantidad)

	if err != nil {
		t.Fatal(err)
	}

	if cantidad != 1 {
		t.Fatalf("esperaba una auditoría de anulación, obtuve %d", cantidad)
	}

	var usuario, operacion, anterior, nuevo string

	err = db.QueryRow(`
		SELECT usuario_id, operacion, estado_anterior, estado_nuevo
		FROM auditoria_boletas
		WHERE boleta_id = $1::uuid
	`, creada.ID).Scan(
		&usuario,
		&operacion,
		&anterior,
		&nuevo,
	)

	if err != nil {
		t.Fatal(err)
	}

	if usuario != "usuario-prueba" ||
		operacion != "ANULAR" ||
		anterior != "EMITIDA" ||
		nuevo != "ANULADA" {
		t.Fatal("registro de auditoría incorrecto")
	}

	t.Logf(
		"Auditoría: usuario=%s, operacion=%s, transición=%s -> %s",
		usuario, operacion, anterior, nuevo,
	)

	// Anular inexistente -> ErrNoEncontrada
	_, err = s.Anular(ctx, "99999999-9999-4999-8999-999999999999", "No existe", "", "usuario-prueba")
	if !errors.Is(err, domain.ErrNoEncontrada) {
		t.Fatalf("esperaba ErrNoEncontrada al anular inexistente, obtuve: %v", err)
	}
}
func TestPostgresBoletaStore_IdentificadoresUnicos(t *testing.T) {
	db := abrirDBPrueba(t)
	s := NewPostgresBoletaStore(db)
	ctx := context.Background()

	entrada := domain.Boleta{
		VentaID:    "11111111-1111-4111-8111-111111111111",
		Estado:     "EMITIDA",
		MontoNeto:  10000,
		MontoIVA:   1900,
		MontoTotal: 11900,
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

	primera, err := s.Crear(ctx, entrada)
	if err != nil {
		t.Fatalf("error creando primera boleta: %v", err)
	}

	t.Cleanup(func() {
		_, _ = db.Exec(
			`DELETE FROM boletas WHERE id = $1::uuid`,
			primera.ID,
		)
	})

	entrada.VentaID = "33333333-3333-4333-8333-333333333333"

	segunda, err := s.Crear(ctx, entrada)
	if err != nil {
		t.Fatalf("error creando segunda boleta: %v", err)
	}

	t.Cleanup(func() {
		_, _ = db.Exec(
			`DELETE FROM boletas WHERE id = $1::uuid`,
			segunda.ID,
		)
	})

	if primera.ID == "" || segunda.ID == "" {
		t.Fatal("las boletas deben tener un identificador")
	}

	if primera.ID == segunda.ID {
		t.Fatal("PostgreSQL generó identificadores duplicados")
	}

	if segunda.Folio <= primera.Folio {
		t.Fatal("los folios deben ser únicos y crecientes")
	}

	if primera.VentaID == segunda.VentaID {
		t.Fatal("las boletas deben conservar sus ventas correspondientes")
	}

	t.Logf("Primera boleta: ID=%s, Folio=%d", primera.ID, primera.Folio)
	t.Logf("Segunda boleta: ID=%s, Folio=%d", segunda.ID, segunda.Folio)
}
