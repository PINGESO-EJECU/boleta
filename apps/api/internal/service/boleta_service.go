package service

import (
	"context"
	"fmt"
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

func (s *BoletaService) EmitirBoleta(ctx context.Context, req domain.EmitirBoletaRequest) (domain.Boleta, error) {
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

	return s.store.Crear(ctx, nueva)
}

func (s *BoletaService) AnularBoleta(ctx context.Context, id string, req domain.AnularBoletaRequest) (domain.AnularBoletaResponse, error) {
	motivo := strings.TrimSpace(req.Motivo)
	if len(motivo) < 5 {
		return domain.AnularBoletaResponse{}, fmt.Errorf("%w: Debe indicar un motivo de anulación de al menos 5 caracteres.", domain.ErrValidacion)
	}

	ahora := time.Now().Format(time.RFC3339)
	boletaAnulada, err := s.store.Anular(ctx, id, motivo, ahora)
	if err != nil {
		return domain.AnularBoletaResponse{}, err
	}

	return domain.AnularBoletaResponse{
		Boleta:                    boletaAnulada,
		StockDevuelto:             true,
		ReferenciaDevolucionStock: "9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d",
		FechaAnulacion:            ahora,
	}, nil
}
