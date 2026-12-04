package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

type verificadorFalso struct {
	permisos []string
}

func (v verificadorFalso) Verificar(*http.Request) (*Claims, error) {
	return &Claims{Sub: "usuario-prueba", Permisos: v.permisos}, nil
}

func probar(t *testing.T, permisos []string, metodo, ruta string, esperado int) {
	t.Helper()

	verificador := verificadorFalso{permisos: permisos}
	handler := Middleware(verificador)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	peticion := httptest.NewRequest(metodo, ruta, nil)
	respuesta := httptest.NewRecorder()
	handler.ServeHTTP(respuesta, peticion)

	if respuesta.Code != esperado {
		t.Fatalf("%s %s: esperaba %d, obtuve %d", metodo, ruta, esperado, respuesta.Code)
	}
}

func TestMatrizAcceso(t *testing.T) {
	casos := []struct {
		nombre   string
		permisos []string
		metodo   string
		ruta     string
		esperado int
	}{
		{"listar con permiso", []string{"boletas:consultar"}, http.MethodGet, "/api/boletas", http.StatusOK},
		{"listar sin permiso", []string{}, http.MethodGet, "/api/boletas", http.StatusForbidden},
		{"emitir con permiso", []string{"boletas:emitir"}, http.MethodPost, "/api/boletas", http.StatusOK},
		{"emitir sin permiso", []string{"boletas:consultar"}, http.MethodPost, "/api/boletas", http.StatusForbidden},
		{"anular con permiso", []string{"boletas:anular"}, http.MethodPost, "/api/boletas/550e8400-e29b-41d4-a716-446655440000/anulacion", http.StatusOK},
		{"anular sin permiso", []string{"boletas:consultar"}, http.MethodPost, "/api/boletas/550e8400-e29b-41d4-a716-446655440000/anulacion", http.StatusForbidden},
		{"healthz sin token", []string{}, http.MethodGet, "/healthz", http.StatusOK},
		{"readyz sin token", []string{}, http.MethodGet, "/readyz", http.StatusOK},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			probar(t, caso.permisos, caso.metodo, caso.ruta, caso.esperado)
		})
	}
}
