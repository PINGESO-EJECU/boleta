package handler

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/kamenrader36/boleta/internal/auth"
	"github.com/kamenrader36/boleta/internal/domain"
	"github.com/kamenrader36/boleta/internal/service"
	"github.com/kamenrader36/boleta/internal/store"
)

func TestHTTPIdempotenciaPostgres(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")

	if dsn == "" {
		t.Skip("DATABASE_URL no definida")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		t.Fatal(err)
	}

	conservarDemo := os.Getenv("BOLETA_DEMO_PERSISTIR") == "1"

	if conservarDemo {
		var nombreDB string

		if err := db.QueryRow("SELECT current_database()").Scan(&nombreDB); err != nil {
			t.Fatal(err)
		}

		if nombreDB != "boleta_test" {
			t.Fatal("la demostración solo puede ejecutarse en boleta_test")
		}
	}

	var clave, ventaID string

	err = db.QueryRow(`
		SELECT gen_random_uuid()::text, gen_random_uuid()::text
	`).Scan(&clave, &ventaID)

	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if conservarDemo && !t.Failed() {
			t.Log("Registros conservados para demostrar durabilidad")
			return
		}

		if _, err := db.Exec(`
			DELETE FROM auditoria_boletas
			WHERE boleta_id IN (
				SELECT id FROM boletas
				WHERE venta_id = $1::uuid
			)
		`, ventaID); err != nil {
			t.Errorf("limpiar auditoría: %v", err)
		}

		if _, err := db.Exec(`
			DELETE FROM claves_idempotencia
			WHERE clave = $1::uuid
		`, clave); err != nil {
			t.Errorf("limpiar clave: %v", err)
		}

		if _, err := db.Exec(`
			DELETE FROM boletas
			WHERE venta_id = $1::uuid
		`, ventaID); err != nil {
			t.Errorf("limpiar boletas: %v", err)
		}
	}()

	crearRouter := func(conexion *sql.DB) http.Handler {
		boletaStore := store.NewPostgresBoletaStore(conexion)
		boletaSvc := service.NewBoletaService(boletaStore)
		boletaHandler := NewBoletaHandler(boletaSvc)

		mux := http.NewServeMux()
		boletaHandler.RegistrarRutas(mux)

		return auth.Middleware(verificadorPrueba{})(mux)
	}

	router := crearRouter(db)

	solicitud := domain.EmitirBoletaRequest{
		VentaID:      ventaID,
		RutComprador: "12345678-5",
		Items: []domain.ItemBoleta{
			{
				ProductoID:     "22222222-2222-4222-8222-222222222222",
				NombreProducto: "Producto Test",
				Cantidad:       2,
				PrecioUnitario: 10000,
			},
		},
	}

	enviar := func(r http.Handler, datos domain.EmitirBoletaRequest, key string) *httptest.ResponseRecorder {
		t.Helper()

		body, err := json.Marshal(datos)
		if err != nil {
			t.Fatal(err)
		}

		req := httptest.NewRequest(
			http.MethodPost,
			"/api/boletas",
			bytes.NewReader(body),
		)

		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		return rec
	}

	sinClave := enviar(router, solicitud, "")

	if sinClave.Code != http.StatusBadRequest {
		t.Fatalf("esperaba 400 sin clave: %d", sinClave.Code)
	}

	primera := enviar(router, solicitud, clave)

	if primera.Code != http.StatusCreated {
		t.Fatalf("esperaba 201: %d, %s",
			primera.Code, primera.Body.String())
	}

	var creada domain.Boleta

	if err := json.Unmarshal(primera.Body.Bytes(), &creada); err != nil {
		t.Fatal(err)
	}

	if creada.ID == "" || creada.Folio == 0 {
		t.Fatal("identificadores inválidos")
	}

	t.Logf("Emisión HTTP: estado=201, ID=%s, Folio=%d",
		creada.ID, creada.Folio)

	nuevaConexion, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer nuevaConexion.Close()

	nuevoRouter := crearRouter(nuevaConexion)

	reintento := enviar(nuevoRouter, solicitud, clave)

	if reintento.Code != http.StatusCreated {
		t.Fatalf("esperaba 201 en reintento: %d", reintento.Code)
	}

	if primera.Body.String() != reintento.Body.String() {
		t.Fatal("el reintento devolvió una respuesta diferente")
	}

	t.Log("Respuesta original recuperada mediante una nueva conexión")

	solicitud.Items[0].Cantidad = 3

	conflicto := enviar(nuevoRouter, solicitud, clave)

	if conflicto.Code != http.StatusConflict {
		t.Fatalf("esperaba 409: %d, %s",
			conflicto.Code, conflicto.Body.String())
	}

	t.Log("Reutilización de clave con datos diferentes: HTTP 409")

	var boletas, claves, items int

	err = db.QueryRow(`
		SELECT
			(SELECT COUNT(*) FROM boletas
			 WHERE venta_id = $1::uuid),
			(SELECT COUNT(*) FROM claves_idempotencia
			 WHERE clave = $2::uuid),
			(SELECT COUNT(*) FROM boleta_items
			 WHERE boleta_id = $3::uuid)
	`, ventaID, clave, creada.ID).Scan(&boletas, &claves, &items)

	if err != nil {
		t.Fatal(err)
	}

	if boletas != 1 || claves != 1 || items != 1 {
		t.Fatalf("registros incorrectos: boletas=%d, claves=%d, items=%d",
			boletas, claves, items)
	}

	t.Logf("PostgreSQL: boletas=%d, claves=%d, items=%d",
		boletas, claves, items)

	var usuario, operacion, hash string
	var estadoHTTP int

	err = db.QueryRow(`
		SELECT usuario_id, operacion, solicitud_hash, estado_http
		FROM claves_idempotencia
		WHERE clave = $1::uuid
	`, clave).Scan(&usuario, &operacion, &hash, &estadoHTTP)

	if err != nil {
		t.Fatal(err)
	}

	if usuario != "usuario-prueba" ||
		operacion != "EMITIR" ||
		len(hash) != 64 ||
		estadoHTTP != http.StatusCreated {
		t.Fatal("registro de idempotencia incorrecto")
	}

	t.Logf("Idempotencia persistida: usuario=%s, operacion=%s, estado=%d",
		usuario, operacion, estadoHTTP)
}
