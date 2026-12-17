package store

import (
	"context"
	"errors"
	"testing"

	"github.com/kamenrader36/boleta/internal/domain"
)

const (
	idEmitida = "550e8400-e29b-41d4-a716-446655440000"
	idAnulada = "660e8400-e29b-41d4-a716-446655440111"
)

func TestMemoriaListarSinFiltro(t *testing.T) {
	s := NewMemoryBoletaStore()
	res, err := s.Listar(context.Background(), "", 0)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if len(res) != 2 {
		t.Fatalf("se esperaban 2 boletas, hubo %d", len(res))
	}
}

func TestMemoriaListarFiltraPorEstado(t *testing.T) {
	s := NewMemoryBoletaStore()
	casos := map[string]int{"EMITIDA": 1, "ANULADA": 1, "INEXISTENTE": 0}
	for estado, esperado := range casos {
		res, err := s.Listar(context.Background(), estado, 0)
		if err != nil {
			t.Fatalf("estado %s: %v", estado, err)
		}
		if len(res) != esperado {
			t.Errorf("estado %s: se esperaban %d, hubo %d", estado, esperado, len(res))
		}
	}
}

func TestMemoriaObtenerPorID(t *testing.T) {
	s := NewMemoryBoletaStore()
	b, err := s.ObtenerPorID(context.Background(), idEmitida)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if b.Folio != 1001 {
		t.Errorf("folio esperado 1001, obtenido %d", b.Folio)
	}
	_, err = s.ObtenerPorID(context.Background(), "no-existe")
	if !errors.Is(err, domain.ErrNoEncontrada) {
		t.Errorf("se esperaba ErrNoEncontrada, obtenido %v", err)
	}
}

func TestMemoriaCrearAsignaFolioCorrelativo(t *testing.T) {
	s := NewMemoryBoletaStore()
	b1, err := s.Crear(context.Background(), domain.Boleta{ID: "nueva-1", Estado: "EMITIDA"})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	b2, _ := s.Crear(context.Background(), domain.Boleta{ID: "nueva-2", Estado: "EMITIDA"})
	if b1.Folio != 1003 || b2.Folio != 1004 {
		t.Errorf("folios esperados 1003 y 1004, obtenidos %d y %d", b1.Folio, b2.Folio)
	}
	res, _ := s.Listar(context.Background(), "", 0)
	if len(res) != 4 {
		t.Errorf("se esperaban 4 boletas, hubo %d", len(res))
	}
}

func TestMemoriaAnularFlujoCompleto(t *testing.T) {
	s := NewMemoryBoletaStore()
	ctx := context.Background()

	b, err := s.Anular(ctx, idEmitida, "error de digitación", "2026-12-04T10:00:00-03:00", "usuario-prueba")
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if b.Estado != "ANULADA" || b.MotivoAnulacion == nil || *b.MotivoAnulacion != "error de digitación" {
		t.Errorf("la boleta no quedó anulada correctamente: %+v", b)
	}

	if _, err = s.Anular(ctx, idEmitida, "otro", "2026-12-04T11:00:00-03:00", "usuario-prueba"); !errors.Is(err, domain.ErrYaAnulada) {
		t.Errorf("se esperaba ErrYaAnulada, obtenido %v", err)
	}
	if _, err = s.Anular(ctx, idAnulada, "otro", "2026-12-04T11:00:00-03:00", "usuario-prueba"); !errors.Is(err, domain.ErrYaAnulada) {
		t.Errorf("la boleta sembrada ya anulada debía dar ErrYaAnulada, obtenido %v", err)
	}
	if _, err = s.Anular(ctx, "no-existe", "x", "2026-12-04T11:00:00-03:00", "usuario-prueba"); !errors.Is(err, domain.ErrNoEncontrada) {
		t.Errorf("se esperaba ErrNoEncontrada, obtenido %v", err)
	}
}
