package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/kamenrader36/boleta/config"
	"github.com/kamenrader36/boleta/internal/auth"
	"github.com/kamenrader36/boleta/internal/handler"
	"github.com/kamenrader36/boleta/internal/service"
	"github.com/kamenrader36/boleta/internal/store"
)

func setupRouter() *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if config.DB == nil {
			http.Error(w, "base de datos no inicializada", http.StatusServiceUnavailable)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := config.DB.PingContext(ctx); err != nil {
			http.Error(w, "base de datos no disponible", http.StatusServiceUnavailable)
			return
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready"))
	})

	return mux
}

func main() {
	config.ConnectDB()

	almacen := store.NewPostgresBoletaStore(config.DB)
	servicio := service.NewBoletaService(almacen)
	manejador := handler.NewBoletaHandler(servicio)

	mux := setupRouter()
	manejador.RegistrarRutas(mux)

	var verificador auth.Verificador
	if url := os.Getenv("AUTH_JWKS_URL"); url != "" {
		v, err := auth.NuevoVerificadorJWKS(url)
		if err != nil {
			log.Fatalf("no se pudo cargar el JWKS de identidad: %v", err)
		}
		verificador = v
	}

	handlerConAuth := auth.Middleware(verificador)(mux)

	slog.Info("servidor iniciado", "servicio", "boleta", "puerto", 8080)

	if err := http.ListenAndServe(":8080", handlerConAuth); err != nil {
		log.Fatalf("Error al iniciar el servidor: %v", err)
	}
}
