package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type verificadorConError struct{}

func (verificadorConError) Verificar(*http.Request) (*Claims, error) {
	return nil, errors.New("sin sesión")
}

func servidorJWKS(t *testing.T) (*httptest.Server, *rsa.PrivateKey) {
	t.Helper()
	clave, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("no se pudo generar la clave: %v", err)
	}
	jwks := map[string]any{"keys": []map[string]string{{
		"kty": "RSA", "kid": "k1", "alg": "RS256", "use": "sig",
		"n": base64.RawURLEncoding.EncodeToString(clave.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(clave.E)).Bytes()),
	}}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jwks)
	}))
	t.Cleanup(srv.Close)
	return srv, clave
}

func firmar(t *testing.T, clave *rsa.PrivateKey, claims jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = "k1"
	firmado, err := tok.SignedString(clave)
	if err != nil {
		t.Fatalf("no se pudo firmar: %v", err)
	}
	return firmado
}

func TestVerificadorConJWKSCaidoRechazaTokens(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "caído", http.StatusInternalServerError)
	}))
	defer srv.Close()

	clave, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("no se pudo generar la clave: %v", err)
	}
	v, err := NuevoVerificadorJWKS(srv.URL)
	if err != nil {
		return
	}
	token := firmar(t, clave, jwt.MapClaims{"sub": "u1", "exp": time.Now().Add(time.Hour).Unix()})
	r := httptest.NewRequest(http.MethodGet, "/api/boletas", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	if _, err := v.Verificar(r); err == nil {
		t.Fatal("un JWKS caído no debe validar tokens")
	}
}

func TestVerificarTokens(t *testing.T) {
	srv, clave := servidorJWKS(t)
	v, err := NuevoVerificadorJWKS(srv.URL)
	if err != nil {
		t.Fatalf("no se pudo crear el verificador: %v", err)
	}
	exp := time.Now().Add(time.Hour).Unix()
	valido := firmar(t, clave, jwt.MapClaims{"sub": "u1", "permisos": []string{"boletas:consultar"}, "exp": exp})

	t.Run("bearer válido", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/api/boletas", nil)
		r.Header.Set("Authorization", "Bearer "+valido)
		c, err := v.Verificar(r)
		if err != nil || c.Sub != "u1" || len(c.Permisos) != 1 {
			t.Fatalf("claims inesperados: %+v, error %v", c, err)
		}
	})

	t.Run("cookie válida", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodGet, "/api/boletas", nil)
		r.AddCookie(&http.Cookie{Name: "sesion", Value: valido})
		if _, err := v.Verificar(r); err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
	})

	casos := map[string]string{
		"sin token":    "",
		"token basura": "Bearer no-es-un-jwt",
		"expirado":     "Bearer " + firmar(t, clave, jwt.MapClaims{"sub": "u1", "exp": time.Now().Add(-time.Hour).Unix()}),
		"sin exp":      "Bearer " + firmar(t, clave, jwt.MapClaims{"sub": "u1"}),
		"sin sub":      "Bearer " + firmar(t, clave, jwt.MapClaims{"exp": exp}),
	}
	for nombre, cabecera := range casos {
		t.Run(nombre, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/api/boletas", nil)
			if cabecera != "" {
				r.Header.Set("Authorization", cabecera)
			}
			if _, err := v.Verificar(r); err == nil {
				t.Error("se esperaba error")
			}
		})
	}
}

func TestMiddlewareSinSesionDevuelve401(t *testing.T) {
	h := Middleware(verificadorConError{})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/boletas", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("se esperaba 401, obtenido %d", rec.Code)
	}
	if rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Errorf("content-type inesperado: %s", rec.Header().Get("Content-Type"))
	}
}

func TestMiddlewareSinVerificadorRechazaOperaciones(t *testing.T) {
	siguiente := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("una solicitud sin autenticación no debe llegar al handler")
		w.WriteHeader(http.StatusOK)
	})

	casos := []struct {
		metodo string
		ruta   string
	}{
		{http.MethodGet, "/api/boletas"},
		{http.MethodHead, "/api/boletas"},
		{http.MethodPost, "/api/boletas"},
		{http.MethodGet, "/api/boletas/abc"},
		{http.MethodHead, "/api/boletas/abc"},
		{http.MethodPost, "/api/boletas/abc/anulacion"},
	}

	for _, caso := range casos {
		t.Run(caso.metodo+" "+caso.ruta, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(caso.metodo, caso.ruta, nil)

			Middleware(nil)(siguiente).ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Errorf("se esperaba 401, obtenido %d", rec.Code)
			}

			if rec.Header().Get("Content-Type") != "application/problem+json" {
				t.Error("se esperaba una respuesta RFC 9457")
			}
		})
	}
}

func TestMiddlewareRutasSinPermiso(t *testing.T) {
	siguiente := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	rec := httptest.NewRecorder()

	Middleware(verificadorConError{})(siguiente).ServeHTTP(
		rec,
		httptest.NewRequest(http.MethodGet, "/api/otra-ruta", nil),
	)

	if rec.Code != http.StatusOK {
		t.Errorf("ruta sin permiso declarado debía pasar, obtenido %d", rec.Code)
	}
}

func TestPermisoRequeridoPorRuta(t *testing.T) {
	casos := []struct{ metodo, ruta, esperado string }{
		{http.MethodGet, "/api/boletas", "boletas:consultar"},
		{http.MethodGet, "/api/boletas/abc", "boletas:consultar"},
		{http.MethodPost, "/api/boletas", "boletas:emitir"},
		{http.MethodPost, "/api/boletas/abc/anulacion", "boletas:anular"},
		{http.MethodDelete, "/api/boletas/abc", ""},
	}
	for _, c := range casos {
		if got := permisoRequerido(c.metodo, c.ruta); got != c.esperado {
			t.Errorf("%s %s: esperado %q, obtenido %q", c.metodo, c.ruta, c.esperado, got)
		}
	}
}
func TestMiddlewareSaludSinVerificador(t *testing.T) {
	siguiente := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	for _, ruta := range []string{"/healthz", "/readyz"} {
		t.Run(ruta, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, ruta, nil)

			Middleware(nil)(siguiente).ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Errorf("se esperaba 200, obtenido %d", rec.Code)
			}
		})
	}
}
