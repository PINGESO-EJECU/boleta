package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kamenrader36/boleta/internal/auth"
	"github.com/kamenrader36/boleta/internal/domain"
	"github.com/kamenrader36/boleta/internal/service"
	"github.com/kamenrader36/boleta/internal/store"
)

type verificadorPrueba struct{}

func (verificadorPrueba) Verificar(_ *http.Request) (*auth.Claims, error) {
	return &auth.Claims{
		Sub: "usuario-prueba",
		Permisos: []string{
			"boletas:consultar",
			"boletas:emitir",
			"boletas:anular",
		},
	}, nil
}

func TestBoletaEndpoints(t *testing.T) {
	boletaStore := store.NewMemoryBoletaStore()
	boletaSvc := service.NewBoletaService(boletaStore)
	boletaHandler := NewBoletaHandler(boletaSvc)

	mux := http.NewServeMux()
	boletaHandler.RegistrarRutas(mux)
	router := auth.Middleware(verificadorPrueba{})(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/boletas?estado=EMITIDA", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("esperaba 200 en listar boletas, obtuvo %d", rec.Code)
	}

	bodyEmitir := []byte(`{"venta_id":"123e4567-e89b-12d3-a456-426614174000","rut_comprador":"12345678-5","items":[{"producto_id":"a1b2c3d4-e5f6-7890-abcd-ef1234567890","nombre_producto":"Item","cantidad":2,"precio_unitario":10000}]}`)
	reqSinKey := httptest.NewRequest(http.MethodPost, "/api/boletas", bytes.NewReader(bodyEmitir))
	recSinKey := httptest.NewRecorder()
	router.ServeHTTP(recSinKey, reqSinKey)
	if recSinKey.Code != http.StatusBadRequest {
		t.Fatalf("esperaba 400 sin Idempotency-Key, obtuvo %d", recSinKey.Code)
	}

	reqConKey := httptest.NewRequest(http.MethodPost, "/api/boletas", bytes.NewReader(bodyEmitir))
	reqConKey.Header.Set(
		"Idempotency-Key",
		"aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee",
	)
	recConKey := httptest.NewRecorder()
	router.ServeHTTP(recConKey, reqConKey)
	if recConKey.Code != http.StatusCreated {
		t.Fatalf("esperaba 201 al emitir boleta, obtuvo %d", recConKey.Code)
	}

	reqReintento := httptest.NewRequest(
		http.MethodPost,
		"/api/boletas",
		bytes.NewReader(bodyEmitir),
	)

	reqReintento.Header.Set(
		"Idempotency-Key",
		"aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee",
	)

	recReintento := httptest.NewRecorder()
	router.ServeHTTP(recReintento, reqReintento)

	if recReintento.Code != http.StatusCreated {
		t.Fatalf(
			"esperaba 201 en reintento, obtuvo %d",
			recReintento.Code,
		)
	}

	if recConKey.Body.String() != recReintento.Body.String() {
		t.Fatal("el reintento devolvió una respuesta diferente")
	}

	t.Log("Reintento HTTP: misma boleta y misma respuesta")

	reqDetalle := httptest.NewRequest(http.MethodGet, "/api/boletas/550e8400-e29b-41d4-a716-446655440000", nil)
	recDetalle := httptest.NewRecorder()
	router.ServeHTTP(recDetalle, reqDetalle)
	if recDetalle.Code != http.StatusOK {
		t.Fatalf("esperaba 200 en obtener boleta, obtuvo %d", recDetalle.Code)
	}

	bodyAnular := []byte(`{"motivo":"Devolución de productos solicitada por cliente"}`)
	reqAnular := httptest.NewRequest(http.MethodPost, "/api/boletas/550e8400-e29b-41d4-a716-446655440000/anulacion", bytes.NewReader(bodyAnular))
	reqAnular.Header.Set("Idempotency-Key", "test-idem-2")
	recAnular := httptest.NewRecorder()
	router.ServeHTTP(recAnular, reqAnular)
	if recAnular.Code != http.StatusOK {
		t.Fatalf("esperaba 200 al anular boleta, obtuvo %d", recAnular.Code)
	}

	reqAnularConflicto := httptest.NewRequest(http.MethodPost, "/api/boletas/660e8400-e29b-41d4-a716-446655440111/anulacion", bytes.NewReader(bodyAnular))
	reqAnularConflicto.Header.Set("Idempotency-Key", "test-idem-3")
	recAnularConflicto := httptest.NewRecorder()
	router.ServeHTTP(recAnularConflicto, reqAnularConflicto)
	if recAnularConflicto.Code != http.StatusConflict {
		t.Fatalf("esperaba 409 al anular boleta ya anulada, obtuvo %d", recAnularConflicto.Code)
	}
}
func TestListarBoletasPorFolio(t *testing.T) {
	svc := service.NewBoletaService(store.NewMemoryBoletaStore())
	h := NewBoletaHandler(svc)

	mux := http.NewServeMux()
	h.RegistrarRutas(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/boletas?folio=1001", nil)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("se esperaba 200, se obtuvo %d", rec.Code)
	}

	var boletas []domain.Boleta

	if err := json.Unmarshal(rec.Body.Bytes(), &boletas); err != nil {
		t.Fatal(err)
	}

	if len(boletas) != 1 || boletas[0].Folio != 1001 {
		t.Fatalf("resultado incorrecto: %+v", boletas)
	}

	for _, folio := range []string{"abc", "0", "-1", "1.5", ""} {
		t.Run("folio_invalido_"+folio, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/boletas?folio="+folio, nil)
			rec := httptest.NewRecorder()

			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("se esperaba 400, se obtuvo %d", rec.Code)
			}
		})
	}
}
