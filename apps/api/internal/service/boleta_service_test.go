package service

import (
	"context"
	"errors"
	"testing"

	"github.com/kamenrader36/boleta/internal/domain"
	"github.com/kamenrader36/boleta/internal/store"
)

const idEmitida = "550e8400-e29b-41d4-a716-446655440000"

func nuevoServicio() *BoletaService {
	return NewBoletaService(store.NewMemoryBoletaStore())
}

func TestServicioListarNormalizaEstado(t *testing.T) {
	svc := nuevoServicio()
	todas, err := svc.ListarBoletas(context.Background(), "")
	if err != nil || len(todas) != 2 {
		t.Fatalf("se esperaban 2 boletas sin error, hubo %d y %v", len(todas), err)
	}
	anuladas, err := svc.ListarBoletas(context.Background(), "  anulada ")
	if err != nil || len(anuladas) != 1 {
		t.Fatalf("se esperaba 1 anulada, hubo %d y %v", len(anuladas), err)
	}
}

func TestServicioObtenerPorID(t *testing.T) {
	svc := nuevoServicio()
	b, err := svc.ObtenerBoletaPorID(context.Background(), idEmitida)
	if err != nil || b.Folio != 1001 {
		t.Fatalf("boleta inesperada: %+v, error %v", b, err)
	}
	_, err = svc.ObtenerBoletaPorID(context.Background(), "no-existe")
	if !errors.Is(err, domain.ErrNoEncontrada) {
		t.Errorf("se esperaba ErrNoEncontrada, obtenido %v", err)
	}
}

func TestServicioEmitirCalculaMontos(t *testing.T) {
	svc := nuevoServicio()
	req := domain.EmitirBoletaRequest{
		VentaID:      "123e4567-e89b-12d3-a456-426614174000",
		RutComprador: "12345678-5",
		Items: []domain.ItemBoleta{
			{ProductoID: "p1", NombreProducto: "Teclado", Cantidad: 2, PrecioUnitario: 25000},
		},
	}
	b, err := svc.EmitirBoleta(context.Background(), req)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if b.Estado != "EMITIDA" || b.MontoTotal != 50000 {
		t.Errorf("estado o total incorrectos: %+v", b)
	}
	if b.MontoNeto != 42016 || b.MontoNeto+b.MontoIVA != b.MontoTotal {
		t.Errorf("neto %d e IVA %d no cuadran con el total", b.MontoNeto, b.MontoIVA)
	}
	if len(b.Items) != 1 || b.Items[0].Subtotal != 50000 {
		t.Errorf("subtotal de ítem incorrecto: %+v", b.Items)
	}
	if b.Folio != 1003 {
		t.Errorf("folio esperado 1003, obtenido %d", b.Folio)
	}
}

func TestServicioEmitirValida(t *testing.T) {
	svc := nuevoServicio()
	itemOK := domain.ItemBoleta{ProductoID: "p1", Cantidad: 1, PrecioUnitario: 1000}
	casos := map[string]domain.EmitirBoletaRequest{
		"sin venta_id":    {Items: []domain.ItemBoleta{itemOK}},
		"venta en blanco": {VentaID: "   ", Items: []domain.ItemBoleta{itemOK}},
		"sin ítems":       {VentaID: "v1"},
		"cantidad cero":   {VentaID: "v1", Items: []domain.ItemBoleta{{ProductoID: "p1", Cantidad: 0, PrecioUnitario: 1000}}},
		"precio cero":     {VentaID: "v1", Items: []domain.ItemBoleta{{ProductoID: "p1", Cantidad: 1, PrecioUnitario: 0}}},
	}
	for nombre, req := range casos {
		t.Run(nombre, func(t *testing.T) {
			_, err := svc.EmitirBoleta(context.Background(), req)
			if !errors.Is(err, domain.ErrValidacion) {
				t.Errorf("se esperaba ErrValidacion, obtenido %v", err)
			}
		})
	}
}

func TestServicioAnularFlujo(t *testing.T) {
	svc := nuevoServicio()
	ctx := context.Background()

	_, err := svc.AnularBoleta(ctx, idEmitida, domain.AnularBoletaRequest{Motivo: "abc"})
	if !errors.Is(err, domain.ErrValidacion) {
		t.Errorf("motivo corto: se esperaba ErrValidacion, obtenido %v", err)
	}

	resp, err := svc.AnularBoleta(ctx, idEmitida, domain.AnularBoletaRequest{Motivo: "  error de digitación  "})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if resp.Boleta.Estado != "ANULADA" || !resp.StockDevuelto || resp.FechaAnulacion == "" {
		t.Errorf("respuesta incorrecta: %+v", resp)
	}

	_, err = svc.AnularBoleta(ctx, idEmitida, domain.AnularBoletaRequest{Motivo: "segundo intento"})
	if !errors.Is(err, domain.ErrYaAnulada) {
		t.Errorf("se esperaba ErrYaAnulada, obtenido %v", err)
	}

	_, err = svc.AnularBoleta(ctx, "no-existe", domain.AnularBoletaRequest{Motivo: "motivo válido"})
	if !errors.Is(err, domain.ErrNoEncontrada) {
		t.Errorf("se esperaba ErrNoEncontrada, obtenido %v", err)
	}
}
