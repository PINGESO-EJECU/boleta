package store

import (
	"context"
	"crypto/rand"
	"fmt"
	"sync"

	"github.com/kamenrader36/boleta/internal/domain"
)

// BoletaStore define el contrato de persistencia (en Hito 2 se implementa con PostgreSQL/sqlc).
type BoletaStore interface {
	Listar(ctx context.Context, estado string, folio int64) ([]domain.Boleta, error)
	ObtenerPorID(ctx context.Context, id string) (domain.Boleta, error)
	Crear(ctx context.Context, boleta domain.Boleta) (domain.Boleta, error)
	Anular(ctx context.Context, id, motivo, fechaAnulacion, usuarioID string) (domain.Boleta, error)
	CrearIdempotente(ctx context.Context, boleta domain.Boleta, clave, usuarioID, solicitudHash string) (domain.Boleta, error)
}

type MemoryBoletaStore struct {
	mu          sync.RWMutex
	boletas     []domain.Boleta
	ultimoFolio int64
	emisiones   map[string]registroEmision
}

type registroEmision struct {
	usuarioID     string
	solicitudHash string
	boleta        domain.Boleta
}

func NewMemoryBoletaStore() *MemoryBoletaStore {
	motivo := "Devolución total de productos por parte del cliente"
	fechaAnul := "2026-11-17T16:20:00-03:00"

	return &MemoryBoletaStore{
		ultimoFolio: 1002,
		boletas: []domain.Boleta{
			{
				ID:           "550e8400-e29b-41d4-a716-446655440000",
				Folio:        1001,
				VentaID:      "123e4567-e89b-12d3-a456-426614174000",
				RutComprador: "12345678-5",
				Estado:       "EMITIDA",
				MontoNeto:    42017,
				MontoIVA:     7983,
				MontoTotal:   50000,
				FechaEmision: "2026-11-17T15:04:05-03:00",
				Items: []domain.ItemBoleta{
					{
						ProductoID:     "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
						NombreProducto: "Teclado Mecánico RGB",
						Cantidad:       2,
						PrecioUnitario: 25000,
						Subtotal:       50000,
					},
				},
			},
			{
				ID:              "660e8400-e29b-41d4-a716-446655440111",
				Folio:           1002,
				VentaID:         "223e4567-e89b-12d3-a456-426614174111",
				RutComprador:    "98765432-1",
				Estado:          "ANULADA",
				MontoNeto:       21008,
				MontoIVA:        3992,
				MontoTotal:      25000,
				FechaEmision:    "2026-11-17T14:00:00-03:00",
				FechaAnulacion:  &fechaAnul,
				MotivoAnulacion: &motivo,
				Items: []domain.ItemBoleta{
					{
						ProductoID:     "b2c3d4e5-f6a7-8901-bcde-f12345678901",
						NombreProducto: "Mouse Gamer Óptico",
						Cantidad:       1,
						PrecioUnitario: 25000,
						Subtotal:       25000,
					},
				},
			},
		},
	}
}

func (s *MemoryBoletaStore) Listar(_ context.Context, estado string, folio int64) ([]domain.Boleta, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	filtradas := make([]domain.Boleta, 0)

	for _, b := range s.boletas {
		if estado != "" && b.Estado != estado {
			continue
		}

		if folio != 0 && b.Folio != folio {
			continue
		}

		filtradas = append(filtradas, b)
	}

	return filtradas, nil
}

func (s *MemoryBoletaStore) ObtenerPorID(_ context.Context, id string) (domain.Boleta, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, b := range s.boletas {
		if b.ID == id {
			return b, nil
		}
	}
	return domain.Boleta{}, domain.ErrNoEncontrada
}

func (s *MemoryBoletaStore) Crear(_ context.Context, boleta domain.Boleta) (domain.Boleta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.crearBloqueado(boleta)
}

func (s *MemoryBoletaStore) crearBloqueado(boleta domain.Boleta) (domain.Boleta, error) {
	if boleta.ID == "" {
		var id [16]byte

		if _, err := rand.Read(id[:]); err != nil {
			return domain.Boleta{}, err
		}

		id[6] = (id[6] & 0x0f) | 0x40
		id[8] = (id[8] & 0x3f) | 0x80

		boleta.ID = fmt.Sprintf(
			"%x-%x-%x-%x-%x",
			id[0:4],
			id[4:6],
			id[6:8],
			id[8:10],
			id[10:16],
		)
	}

	s.ultimoFolio++
	boleta.Folio = s.ultimoFolio
	s.boletas = append(s.boletas, boleta)

	return boleta, nil
}

func (s *MemoryBoletaStore) Anular(_ context.Context, id, motivo, fechaAnulacion, usuarioID string) (domain.Boleta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.boletas {
		if s.boletas[i].ID == id {
			if s.boletas[i].Estado == "ANULADA" {
				return domain.Boleta{}, domain.ErrYaAnulada
			}
			s.boletas[i].Estado = "ANULADA"
			s.boletas[i].FechaAnulacion = &fechaAnulacion
			s.boletas[i].MotivoAnulacion = &motivo
			return s.boletas[i], nil
		}
	}
	return domain.Boleta{}, domain.ErrNoEncontrada
}

func (s *MemoryBoletaStore) CrearIdempotente(
	_ context.Context,
	boleta domain.Boleta,
	clave, usuarioID, solicitudHash string,
) (domain.Boleta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.emisiones == nil {
		s.emisiones = make(map[string]registroEmision)
	}

	if registro, existe := s.emisiones[clave]; existe {
		if registro.usuarioID != usuarioID ||
			registro.solicitudHash != solicitudHash {
			return domain.Boleta{}, domain.ErrConflictoIdempotencia
		}

		guardada := registro.boleta
		guardada.Items = append([]domain.ItemBoleta(nil), guardada.Items...)
		return guardada, nil
	}

	creada, err := s.crearBloqueado(boleta)
	if err != nil {
		return domain.Boleta{}, err
	}

	guardada := creada
	guardada.Items = append([]domain.ItemBoleta(nil), creada.Items...)

	s.emisiones[clave] = registroEmision{
		usuarioID:     usuarioID,
		solicitudHash: solicitudHash,
		boleta:        guardada,
	}

	return creada, nil
}
