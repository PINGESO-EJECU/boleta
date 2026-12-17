package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/kamenrader36/boleta/internal/auth"
	"github.com/kamenrader36/boleta/internal/domain"
	"github.com/kamenrader36/boleta/internal/service"
)

type BoletaHandler struct {
	service *service.BoletaService
}

func NewBoletaHandler(svc *service.BoletaService) *BoletaHandler {
	return &BoletaHandler{service: svc}
}

func (h *BoletaHandler) RegistrarRutas(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/boletas", h.ListarBoletas)
	mux.HandleFunc("POST /api/boletas", h.EmitirBoleta)
	mux.HandleFunc("GET /api/boletas/{id}", h.ObtenerBoletaPorID)
	mux.HandleFunc("POST /api/boletas/{id}/anulacion", h.AnularBoleta)
}

func responderProblema(w http.ResponseWriter, status int, title, detail, instance string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(domain.ProblemaRFC9457{
		Type:     "about:blank",
		Title:    title,
		Status:   status,
		Detail:   detail,
		Instance: instance,
	})
}

func (h *BoletaHandler) ListarBoletas(w http.ResponseWriter, r *http.Request) {
	estado := r.URL.Query().Get("estado")
	var folio int64

	if r.URL.Query().Has("folio") {
		valor, err := strconv.ParseInt(r.URL.Query().Get("folio"), 10, 64)

		if err != nil || valor <= 0 {
			responderProblema(
				w,
				http.StatusBadRequest,
				"Bad Request",
				"El folio debe ser un número entero mayor a 0.",
				r.URL.Path,
			)
			return
		}

		folio = valor
	}

	boletas, err := h.service.ListarBoletas(r.Context(), estado, folio)
	if err != nil {
		responderProblema(w, http.StatusInternalServerError, "Internal Server Error", "Error interno al listar boletas.", r.URL.Path)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(boletas)
}

func (h *BoletaHandler) EmitirBoleta(w http.ResponseWriter, r *http.Request) {
	usuarioID, autenticado := auth.UsuarioID(r.Context())

	if !autenticado {
		responderProblema(
			w,
			http.StatusUnauthorized,
			"Unauthorized",
			"Sesión inválida o ausente.",
			r.URL.Path,
		)
		return
	}

	clave := strings.TrimSpace(r.Header.Get("Idempotency-Key"))

	if !service.ClaveIdempotenciaValida(clave) {
		responderProblema(
			w,
			http.StatusBadRequest,
			"Bad Request",
			"El header Idempotency-Key es obligatorio y debe ser un UUID válido.",
			r.URL.Path,
		)
		return
	}

	var req domain.EmitirBoletaRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		responderProblema(
			w,
			http.StatusBadRequest,
			"Bad Request",
			"Payload JSON inválido.",
			r.URL.Path,
		)
		return
	}

	nueva, err := h.service.EmitirBoletaIdempotente(
		r.Context(),
		req,
		clave,
		usuarioID,
	)

	if err != nil {
		switch {
		case errors.Is(err, domain.ErrConflictoIdempotencia):
			responderProblema(
				w,
				http.StatusConflict,
				"Conflict",
				"La clave de idempotencia ya fue utilizada para otra solicitud.",
				r.URL.Path,
			)

		case errors.Is(err, domain.ErrValidacion):
			responderProblema(
				w,
				http.StatusUnprocessableEntity,
				"Unprocessable Entity",
				err.Error(),
				r.URL.Path,
			)

		default:
			responderProblema(
				w,
				http.StatusInternalServerError,
				"Internal Server Error",
				"Error interno al emitir boleta.",
				r.URL.Path,
			)
		}

		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(nueva)
}

func (h *BoletaHandler) ObtenerBoletaPorID(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	boleta, err := h.service.ObtenerBoletaPorID(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrNoEncontrada) {
			responderProblema(w, http.StatusNotFound, "Not Found", "No existe una boleta con el ID especificado.", r.URL.Path)
			return
		}
		responderProblema(w, http.StatusInternalServerError, "Internal Server Error", "Error interno al consultar boleta.", r.URL.Path)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(boleta)
}

func (h *BoletaHandler) AnularBoleta(w http.ResponseWriter, r *http.Request) {
	usuarioID, autenticado := auth.UsuarioID(r.Context())

	if !autenticado {
		responderProblema(
			w,
			http.StatusUnauthorized,
			"Unauthorized",
			"Sesión inválida o ausente.",
			r.URL.Path,
		)
		return
	}

	if strings.TrimSpace(r.Header.Get("Idempotency-Key")) == "" {
		responderProblema(w, http.StatusBadRequest, "Bad Request", "El header Idempotency-Key es obligatorio para anular una boleta y devolver stock.", r.URL.Path)
		return
	}

	var req domain.AnularBoletaRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		responderProblema(w, http.StatusUnprocessableEntity, "Unprocessable Entity", "Debe indicar un motivo de anulación de al menos 5 caracteres.", r.URL.Path)
		return
	}

	id := r.PathValue("id")
	resp, err := h.service.AnularBoleta(r.Context(), id, req, usuarioID)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrValidacion):
			responderProblema(w, http.StatusUnprocessableEntity, "Unprocessable Entity", err.Error(), r.URL.Path)
		case errors.Is(err, domain.ErrNoEncontrada):
			responderProblema(w, http.StatusNotFound, "Not Found", "No existe una boleta con el ID especificado.", r.URL.Path)
		case errors.Is(err, domain.ErrYaAnulada):
			responderProblema(w, http.StatusConflict, "Conflict", "La boleta ya se encuentra ANULADA; no se puede volver a devolver el stock.", r.URL.Path)
		default:
			responderProblema(w, http.StatusInternalServerError, "Internal Server Error", "Error interno al anular boleta.", r.URL.Path)
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}
