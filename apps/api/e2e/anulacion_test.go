package e2e

import (
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const base = "http://127.0.0.1:8080"

func prepararIdentidad(t *testing.T) (string, string) {
	t.Helper()

	publica, privada, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]string{
				{
					"kty": "OKP",
					"crv": "Ed25519",
					"kid": "e2e",
					"alg": "EdDSA",
					"use": "sig",
					"x":   base64.RawURLEncoding.EncodeToString(publica),
				},
			},
		})
	}))

	t.Cleanup(servidor.Close)

	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, jwt.MapClaims{
		"sub": "usuario-e2e",
		"exp": time.Now().Add(time.Hour).Unix(),
		"permisos": []string{
			"boletas:consultar",
			"boletas:emitir",
			"boletas:anular",
		},
	})

	token.Header["kid"] = "e2e"

	firmado, err := token.SignedString(privada)
	if err != nil {
		t.Fatal(err)
	}

	return servidor.URL, firmado
}

func levantarAPI(t *testing.T, dbURL, jwksURL string) {
	t.Helper()
	nombreBinario := "api"

	if runtime.GOOS == "windows" {
		nombreBinario += ".exe"
	}

	bin := filepath.Join(t.TempDir(), nombreBinario)
	build := exec.Command("go", "build", "-o", bin, "./cmd/api")
	build.Dir = ".."
	if salida, err := build.CombinedOutput(); err != nil {
		t.Fatalf("no compila la API: %v\n%s", err, salida)
	}
	cmd := exec.Command(bin)
	cmd.Env = append(
		os.Environ(),
		"DATABASE_URL="+dbURL,
		"AUTH_JWKS_URL="+jwksURL,
	)

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("no inicia la API: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	limite := time.Now().Add(15 * time.Second)
	for time.Now().Before(limite) {
		resp, err := http.Get(base + "/readyz")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal("la API no quedó lista a tiempo")
}

func enviar(metodo, ruta, clave, cuerpo, token string) (int, []byte, error) {
	req, err := http.NewRequest(metodo, base+ruta, strings.NewReader(cuerpo))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	if clave != "" {
		req.Header.Set("Idempotency-Key", clave)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	datos, err := io.ReadAll(resp.Body)
	return resp.StatusCode, datos, err
}

func crearBoleta(t *testing.T, dbURL string) string {
	t.Helper()
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var id string
	err = db.QueryRow(`
		INSERT INTO boletas (venta_id, monto_neto, monto_iva, monto_total)
		VALUES (gen_random_uuid(), 42017, 7983, 50000)
		RETURNING id::text`).Scan(&id)
	if err != nil {
		t.Fatalf("no se pudo crear la boleta de prueba: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(`
			DELETE FROM auditoria_boletas
			WHERE boleta_id = $1::uuid
		`, id); err != nil {
			t.Errorf("limpiar auditoría: %v", err)
		}

		if _, err := db.Exec(`
			DELETE FROM boletas
			WHERE id = $1::uuid
		`, id); err != nil {
			t.Errorf("limpiar boleta: %v", err)
		}
	})
	return id
}

func normalizarGolden(texto string) string {
	texto = strings.ReplaceAll(texto, "\r\n", "\n")
	return strings.TrimRight(texto, "\n")
}

func compararGolden(t *testing.T, nombre, obtenido string) {
	t.Helper()
	ruta := filepath.Join("testdata", nombre)
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(ruta, []byte(obtenido), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	esperado, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatal(err)
	}
	if normalizarGolden(string(esperado)) != normalizarGolden(obtenido) {
		t.Errorf("el reporte no coincide con el golden\nobtenido:\n%s\nesperado:\n%s", obtenido, esperado)
	}
}

func TestAnulacionConcurrente(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL no está definida: se omite el e2e")
	}

	id := crearBoleta(t, dbURL)
	jwksURL, token := prepararIdentidad(t)

	levantarAPI(t, dbURL, jwksURL)

	const motivo = `{"motivo":"Anulación concurrente de prueba"}`

	inicio := make(chan struct{})
	codigos := make([]int, 2)
	errores := make([]error, 2)

	var wg sync.WaitGroup

	for i := 0; i < 2; i++ {
		wg.Add(1)

		go func(i int) {
			defer wg.Done()
			<-inicio

			clave := fmt.Sprintf(
				"00000000-0000-4000-8000-%012d",
				i+1,
			)

			codigos[i], _, errores[i] = enviar(
				http.MethodPost,
				"/api/boletas/"+id+"/anulacion",
				clave,
				motivo,
				token,
			)
		}(i)
	}

	close(inicio)
	wg.Wait()

	for _, err := range errores {
		if err != nil {
			t.Fatalf("falló una petición: %v", err)
		}
	}

	sort.Ints(codigos)

	codigo, datos, err := enviar(
		http.MethodGet,
		"/api/boletas/"+id,
		"",
		"",
		token,
	)

	if err != nil || codigo != http.StatusOK {
		t.Fatalf("no se pudo consultar la boleta: %d %v", codigo, err)
	}

	var boleta struct {
		Estado string `json:"estado"`
	}

	if err := json.Unmarshal(datos, &boleta); err != nil {
		t.Fatal(err)
	}

	reporte := fmt.Sprintf(
		"anulaciones_concurrentes: %d, %d\nestado_final: %s\n",
		codigos[0],
		codigos[1],
		boleta.Estado,
	)

	t.Logf("\n%s", reporte)

	compararGolden(t, "anulacion_concurrente.golden.md", reporte)

	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var auditorias int

	err = db.QueryRow(`
		SELECT COUNT(*)
		FROM auditoria_boletas
		WHERE boleta_id = $1::uuid
		  AND operacion = 'ANULAR'
		  AND usuario_id = 'usuario-e2e'
		  AND estado_anterior = 'EMITIDA'
		  AND estado_nuevo = 'ANULADA'
	`, id).Scan(&auditorias)

	if err != nil {
		t.Fatal(err)
	}

	if auditorias != 1 {
		t.Fatalf("esperaba una auditoría, obtuve %d", auditorias)
	}

	t.Logf("Auditorías de anulación persistidas: %d", auditorias)
}
