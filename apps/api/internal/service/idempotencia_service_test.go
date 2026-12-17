package service

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/kamenrader36/boleta/internal/domain"
)

func solicitudEmisionPrueba() domain.EmitirBoletaRequest {
	return domain.EmitirBoletaRequest{
		VentaID:      "123e4567-e89b-12d3-a456-426614174000",
		RutComprador: "12345678-5",
		Items: []domain.ItemBoleta{
			{
				ProductoID:     "22222222-2222-4222-8222-222222222222",
				NombreProducto: "Teclado",
				Cantidad:       2,
				PrecioUnitario: 25000,
			},
		},
	}
}

func TestServicioEmitirIdempotente(t *testing.T) {
	svc := nuevoServicio()
	ctx := context.Background()

	req := solicitudEmisionPrueba()
	clave := "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
	usuario := "usuario-prueba-1"

	primera, err := svc.EmitirBoletaIdempotente(
		ctx, req, clave, usuario,
	)
	if err != nil {
		t.Fatal(err)
	}

	segunda, err := svc.EmitirBoletaIdempotente(
		ctx, req, clave, usuario,
	)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(primera, segunda) {
		t.Fatal("el reintento devolvió una boleta diferente")
	}

	if primera.ID == "" || primera.Folio == 0 {
		t.Fatal("identificadores inválidos")
	}

	if primera.MontoTotal != 50000 {
		t.Fatalf("monto total incorrecto: %d", primera.MontoTotal)
	}

	t.Logf("Emisión original: ID=%s, Folio=%d",
		primera.ID, primera.Folio)

	t.Logf("Reintento: ID=%s, Folio=%d",
		segunda.ID, segunda.Folio)

	normalizada, err := svc.EmitirBoletaIdempotente(
		ctx, req, " "+strings.ToUpper(clave)+" ", usuario,
	)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(primera, normalizada) {
		t.Fatal("la normalización de la clave produjo otra boleta")
	}

	modificada := solicitudEmisionPrueba()
	modificada.Items[0].Cantidad = 3

	_, err = svc.EmitirBoletaIdempotente(
		ctx, modificada, clave, usuario,
	)
	if !errors.Is(err, domain.ErrConflictoIdempotencia) {
		t.Fatalf("esperaba conflicto por datos diferentes: %v", err)
	}

	t.Log("Solicitud modificada: rechazada correctamente")

	_, err = svc.EmitirBoletaIdempotente(
		ctx, req, clave, "usuario-prueba-2",
	)
	if !errors.Is(err, domain.ErrConflictoIdempotencia) {
		t.Fatalf("esperaba conflicto por usuario diferente: %v", err)
	}

	t.Log("Usuario diferente: rechazado correctamente")

	boletas, err := svc.ListarBoletas(ctx, "", 0)
	if err != nil {
		t.Fatal(err)
	}

	if len(boletas) != 3 {
		t.Fatalf("esperaba 3 boletas en total, obtuve %d", len(boletas))
	}

	t.Log("Dos boletas iniciales y una nueva: sin duplicados")
}

func TestServicioEmitirIdempotenteValida(t *testing.T) {
	casos := []struct {
		nombre  string
		clave   string
		usuario string
	}{
		{
			nombre:  "clave ausente",
			clave:   "",
			usuario: "usuario-prueba",
		},
		{
			nombre:  "clave inválida",
			clave:   "abc",
			usuario: "usuario-prueba",
		},
		{
			nombre:  "usuario ausente",
			clave:   "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee",
			usuario: "",
		},
		{
			nombre:  "usuario en blanco",
			clave:   "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee",
			usuario: "   ",
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			svc := nuevoServicio()
			ctx := context.Background()

			_, err := svc.EmitirBoletaIdempotente(
				ctx,
				solicitudEmisionPrueba(),
				caso.clave,
				caso.usuario,
			)

			if !errors.Is(err, domain.ErrValidacion) {
				t.Fatalf("esperaba ErrValidacion: %v", err)
			}

			boletas, err := svc.ListarBoletas(ctx, "", 0)
			if err != nil {
				t.Fatal(err)
			}

			if len(boletas) != 2 {
				t.Fatal("una solicitud inválida modificó el almacenamiento")
			}
		})
	}
}
