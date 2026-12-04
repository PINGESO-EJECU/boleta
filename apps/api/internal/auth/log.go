package auth

import (
	"log/slog"
	"net/http"
	"time"
)

func slogInfo(r *http.Request, estado int, duracion time.Duration) {
	slog.Info("solicitud http",
		"servicio", "boleta",
		"version", "dev",
		"request_id", r.Header.Get("X-Request-Id"),
		"metodo", r.Method,
		"ruta", r.URL.Path,
		"estado", estado,
		"duracion_ms", duracion.Milliseconds(),
	)
}
