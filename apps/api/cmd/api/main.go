package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/kamenrader36/boleta/config"      // Hito 2: reemplazar por internal/store con pgxpool
	"github.com/kamenrader36/boleta/controllers" // Hito 2: eliminar paquete de ejemplo "tareas"
	"github.com/kamenrader36/boleta/internal/handler"
	"github.com/kamenrader36/boleta/internal/service"
	"github.com/kamenrader36/boleta/internal/store"
)

func setupRouter() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/tareas", controllers.GetTareas)        // Hito 2: eliminar rutas legacy de tareas
	mux.HandleFunc("POST /api/tareas", controllers.CreateTarea)     // Hito 2: eliminar rutas legacy de tareas
	mux.HandleFunc("OPTIONS /api/tareas", controllers.GetTareas)    // Hito 2: eliminar rutas legacy de tareas
	mux.HandleFunc("GET /api/v1/tareas", controllers.GetTareas)     // Hito 2: eliminar rutas legacy de tareas
	mux.HandleFunc("POST /api/v1/tareas", controllers.CreateTarea)  // Hito 2: eliminar rutas legacy de tareas
	mux.HandleFunc("OPTIONS /api/v1/tareas", controllers.GetTareas) // Hito 2: eliminar rutas legacy de tareas

	var boletaStore store.BoletaStore
	if config.DB != nil {
		boletaStore = store.NewPostgresBoletaStore(config.DB)
	} else {
		boletaStore = store.NewMemoryBoletaStore()
	}
	boletaSvc := service.NewBoletaService(boletaStore)
	boletaHandler := handler.NewBoletaHandler(boletaSvc)
	boletaHandler.RegistrarRutas(mux) // Hito 2: envolver mux con humago.New(mux, config) y middleware JWT/slog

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
	mux.HandleFunc("GET /api/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		for _, ruta := range []string{"contracts/openapi.yaml", "../../contracts/openapi.yaml"} {
			if data, err := os.ReadFile(ruta); err == nil {
				w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
				_, _ = w.Write(data)
				return
			}
		}
		http.Error(w, "contrato OpenAPI no encontrado", http.StatusNotFound)
	})

	mux.HandleFunc("GET /api/docs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html>
			<html lang="es">
				<head>
  					<meta charset="utf-8" />
  					<title>API Boletas - Swagger UI</title>
  					<link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css" />
				</head>
				<body>
  					<div id="swagger-ui"></div>
  					<script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  					<script>
    				SwaggerUIBundle({ url: "/api/openapi.yaml", dom_id: "#swagger-ui" });
  					</script>
				</body>
			</html>`))
	})
	return mux
}

func main() { // Hito 2: validar variables obligatorias al iniciar y abortar si falta alguna
	config.ConnectDB() // Hito 2: solo abrir pool sin crear tablas (las migraciones las corre el contenedor migrate)

	mux := setupRouter()

	fmt.Println("Servidor corriendo en el puerto 8080 (PostgreSQL)") // Hito 2: reemplazar fmt.Println por log/slog en formato JSON
	if err := http.ListenAndServe(":8080", mux); err != nil {
		log.Fatalf("Error al iniciar el servidor: %v", err)
	}
}
