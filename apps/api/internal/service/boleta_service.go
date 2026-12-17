package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/kamenrader36/boleta/internal/domain"
	"github.com/kamenrader36/boleta/internal/store"
)

type BoletaService struct {
	store store.BoletaStore
}

func NewBoletaService(s store.BoletaStore) *BoletaService {
	return &BoletaService{store: s}
}

func (s *BoletaService) ListarBoletas(ctx context.Context, estado string, folio int64) ([]domain.Boleta, error) {
	estadoLimpio := strings.ToUpper(strings.TrimSpace(estado))

	return s.store.Listar(ctx, estadoLimpio, folio)
}

func (s *BoletaService) ObtenerBoletaPorID(ctx context.Context, id string) (domain.Boleta, error) {
	return s.store.ObtenerPorID(ctx, id)
}

func prepararEmision(req domain.EmitirBoletaRequest) (domain.Boleta, error) {
	if strings.TrimSpace(req.VentaID) == "" || len(req.Items) == 0 {
		return domain.Boleta{}, fmt.Errorf("%w: Se requiere venta_id y al menos un ítem válido.", domain.ErrValidacion)
	}

	var montoTotal int64
	itemsCalculados := make([]domain.ItemBoleta, 0, len(req.Items))
	for _, it := range req.Items {
		if it.Cantidad <= 0 || it.PrecioUnitario <= 0 {
			return domain.Boleta{}, fmt.Errorf("%w: La cantidad y el precio_unitario en pesos deben ser enteros mayores a 0.", domain.ErrValidacion)
		}
		sub := int64(it.Cantidad) * it.PrecioUnitario
		it.Subtotal = sub
		montoTotal += sub
		itemsCalculados = append(itemsCalculados, it)
	}

	montoNeto := (montoTotal * 100) / 119
	montoIVA := montoTotal - montoNeto

	nueva := domain.Boleta{
		VentaID:      req.VentaID,
		RutComprador: req.RutComprador,
		Estado:       "EMITIDA",
		MontoNeto:    montoNeto,
		MontoIVA:     montoIVA,
		MontoTotal:   montoTotal,
		FechaEmision: time.Now().Format(time.RFC3339),
		Items:        itemsCalculados,
	}

	return nueva, nil
}

func (s *BoletaService) EmitirBoleta(
	ctx context.Context,
	req domain.EmitirBoletaRequest,
) (domain.Boleta, error) {
	nueva, err := prepararEmision(req)
	if err != nil {
		return domain.Boleta{}, err
	}

	return s.store.Crear(ctx, nueva)
}

var formatoClaveIdempotencia = regexp.MustCompile(
	`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`,
)

func ClaveIdempotenciaValida(clave string) bool {
	return formatoClaveIdempotencia.MatchString(
		strings.TrimSpace(clave),
	)
}

func (s *BoletaService) EmitirBoletaIdempotente(
	ctx context.Context,
	req domain.EmitirBoletaRequest,
	clave string,
	usuarioID string,
) (domain.Boleta, error) {
	clave = strings.ToLower(strings.TrimSpace(clave))

	if !ClaveIdempotenciaValida(clave) {
		return domain.Boleta{}, fmt.Errorf(
			"%w: Idempotency-Key debe ser un UUID válido.",
			domain.ErrValidacion,
		)
	}

	if strings.TrimSpace(usuarioID) == "" {
		return domain.Boleta{}, fmt.Errorf(
			"%w: Se requiere un usuario autenticado.",
			domain.ErrValidacion,
		)
	}

	nueva, err := prepararEmision(req)
	if err != nil {
		return domain.Boleta{}, err
	}

	solicitudJSON, err := json.Marshal(req)
	if err != nil {
		return domain.Boleta{}, fmt.Errorf(
			"serializar solicitud: %w", err,
		)
	}

	hash := sha256.Sum256(solicitudJSON)
	solicitudHash := hex.EncodeToString(hash[:])

	return s.store.CrearIdempotente(
		ctx, nueva, clave, usuarioID, solicitudHash,
	)
}

func (s *BoletaService) AnularBoleta(ctx context.Context, id string, req domain.AnularBoletaRequest, usuarioID string) (domain.AnularBoletaResponse, error) {
	if strings.TrimSpace(usuarioID) == "" {
		return domain.AnularBoletaResponse{}, fmt.Errorf("%w: Usuario inválido.", domain.ErrValidacion)
	}

	motivo := strings.TrimSpace(req.Motivo)
	if len(motivo) < 5 {
		return domain.AnularBoletaResponse{}, fmt.Errorf("%w: Debe indicar un motivo de anulación de al menos 5 caracteres.", domain.ErrValidacion)
	}

	ahora := time.Now().Format(time.RFC3339)

	boletaAnulada, err := s.store.Anular(ctx, id, motivo, ahora, usuarioID)
	if err != nil {
		return domain.AnularBoletaResponse{}, err
	}

	return domain.AnularBoletaResponse{
		Boleta:         boletaAnulada,
		StockDevuelto:  false,
		FechaAnulacion: ahora,
	}, nil
}
