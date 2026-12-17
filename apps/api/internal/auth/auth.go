package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
)

type Claims struct {
	Sub      string   `json:"sub"`
	Permisos []string `json:"permisos"`
}

type Verificador interface {
	Verificar(r *http.Request) (*Claims, error)
}

type jwksVerificador struct {
	jwks keyfunc.Keyfunc
}

func NuevoVerificadorJWKS(url string) (Verificador, error) {
	jwks, err := keyfunc.NewDefault([]string{url})
	if err != nil {
		return nil, err
	}
	return &jwksVerificador{jwks: jwks}, nil
}

func (v *jwksVerificador) Verificar(r *http.Request) (*Claims, error) {
	token := ""
	if cookie, err := r.Cookie("sesion"); err == nil {
		token = cookie.Value
	}
	if token == "" {
		authorization := r.Header.Get("Authorization")
		if strings.HasPrefix(authorization, "Bearer ") {
			token = strings.TrimPrefix(authorization, "Bearer ")
		}
	}
	if token == "" {
		return nil, errors.New("token ausente")
	}

	parsed, err := jwt.Parse(token, v.jwks.Keyfunc,
		jwt.WithValidMethods([]string{"EdDSA", "RS256"}),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !parsed.Valid {
		return nil, errors.New("token inválido")
	}

	claims := &Claims{}
	raw, err := json.Marshal(parsed.Claims)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, claims); err != nil {
		return nil, err
	}
	if claims.Sub == "" {
		return nil, errors.New("token sin usuario")
	}
	return claims, nil
}

func permisoRequerido(method, ruta string) string {
	switch {
	case (method == http.MethodGet || method == http.MethodHead) && ruta == "/api/boletas":
		return "boletas:consultar"
	case (method == http.MethodGet || method == http.MethodHead) && strings.HasPrefix(ruta, "/api/boletas/"):
		return "boletas:consultar"
	case method == http.MethodPost && ruta == "/api/boletas":
		return "boletas:emitir"
	case method == http.MethodPost && strings.HasSuffix(ruta, "/anulacion"):
		return "boletas:anular"
	default:
		return ""
	}
}

func problema(w http.ResponseWriter, status int, titulo, detalle string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type":   "about:blank",
		"title":  titulo,
		"status": status,
		"detail": detalle,
	})
}

func Middleware(verificador Verificador) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			inicio := time.Now()

			registrado := &statusRecorder{ResponseWriter: w, estado: http.StatusOK}
			defer func() {
				slogInfo(r, registrado.estado, time.Since(inicio))
			}()

			if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
				next.ServeHTTP(registrado, r)
				return
			}

			permiso := permisoRequerido(r.Method, r.URL.Path)
			if permiso == "" {
				next.ServeHTTP(registrado, r)
				return
			}

			if verificador == nil {
				problema(
					registrado,
					http.StatusUnauthorized,
					"No autenticado",
					"Sesión inválida o ausente",
				)
				return
			}

			claims, err := verificador.Verificar(r)
			if err != nil {
				problema(registrado, http.StatusUnauthorized, "No autenticado", "Sesión inválida o ausente")
				return
			}

			for _, p := range claims.Permisos {
				if p == permiso {
					ctx := context.WithValue(r.Context(), claimsKey{}, claims)
					next.ServeHTTP(registrado, r.WithContext(ctx))
					return
				}
			}

			problema(registrado, http.StatusForbidden, "Sin permiso", "No tienes el permiso requerido")
		})
	}
}

type claimsKey struct{}

func UsuarioID(ctx context.Context) (string, bool) {
	claims, ok := ctx.Value(claimsKey{}).(*Claims)

	if !ok || claims == nil || strings.TrimSpace(claims.Sub) == "" {
		return "", false
	}

	return claims.Sub, true
}

type statusRecorder struct {
	http.ResponseWriter
	estado int
}

func (s *statusRecorder) WriteHeader(codigo int) {
	s.estado = codigo
	s.ResponseWriter.WriteHeader(codigo)
}
