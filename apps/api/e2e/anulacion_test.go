package e2e

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const base = "http://127.0.0.1:8080"

func levantarAPI(t *testing.T, dbURL string) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "api")
	build := exec.Command("go", "build", "-o", bin, "./cmd/api")
	build.Dir = ".."
	if salida, err := build.CombinedOutput(); err != nil {
		t.Fatalf("no compila la API: %v\n%s", err, salida)
	}
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "DATABASE_URL="+dbURL)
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

func enviar(metodo, ruta, clave, cuerpo string) (int, []byte, error) {
	req, err := http.NewRequest(metodo, base+ruta, strings.NewReader(cuerpo))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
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
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM boletas WHERE id = $1::uuid`, id) })
	return id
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
	if string(esperado) != obtenido {
		t.Errorf("el reporte no coincide con el golden\nobtenido:\n%s\nesperado:\n%s", obtenido, esperado)
	}
}

func TestAnulacionConcurrente(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL no está definida: se omite el e2e")
	}
	id := crearBoleta(t, dbURL)
	levantarAPI(t, dbURL)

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
			clave := fmt.Sprintf("anulacion-e2e-%d", i)
			codigos[i], _, errores[i] = enviar(http.MethodPost, "/api/boletas/"+id+"/anulacion", clave, motivo)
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

	codigo, datos, err := enviar(http.MethodGet, "/api/boletas/"+id, "", "")
	if err != nil || codigo != http.StatusOK {
		t.Fatalf("no se pudo consultar la boleta: %d %v", codigo, err)
	}
	var boleta struct {
		Estado string `json:"estado"`
	}
	if err := json.Unmarshal(datos, &boleta); err != nil {
		t.Fatal(err)
	}

	reporte := fmt.Sprintf("anulaciones_concurrentes: %d, %d\nestado_final: %s\n", codigos[0], codigos[1], boleta.Estado)
	compararGolden(t, "anulacion_concurrente.golden.md", reporte)
}
