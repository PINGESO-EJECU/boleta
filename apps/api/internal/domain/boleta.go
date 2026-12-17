package domain

import "errors"

var (
	ErrNoEncontrada          = errors.New("no existe una boleta con el ID especificado")
	ErrYaAnulada             = errors.New("la boleta ya se encuentra ANULADA; no se puede volver a devolver el stock")
	ErrValidacion            = errors.New("error de validación en los datos de la boleta")
	ErrConflictoIdempotencia = errors.New("la clave de idempotencia ya fue utilizada para otra solicitud")
)

type ItemBoleta struct {
	ProductoID     string `json:"producto_id"`
	NombreProducto string `json:"nombre_producto"`
	Cantidad       int32  `json:"cantidad"`
	PrecioUnitario int64  `json:"precio_unitario"`
	Subtotal       int64  `json:"subtotal"`
}

type Boleta struct {
	ID              string       `json:"id"`
	Folio           int64        `json:"folio"`
	VentaID         string       `json:"venta_id"`
	RutComprador    string       `json:"rut_comprador,omitempty"`
	Estado          string       `json:"estado"`
	MontoNeto       int64        `json:"monto_neto"`
	MontoIVA        int64        `json:"monto_iva"`
	MontoTotal      int64        `json:"monto_total"`
	FechaEmision    string       `json:"fecha_emision"`
	FechaAnulacion  *string      `json:"fecha_anulacion"`
	MotivoAnulacion *string      `json:"motivo_anulacion"`
	Items           []ItemBoleta `json:"items"`
}

type EmitirBoletaRequest struct {
	VentaID      string       `json:"venta_id"`
	RutComprador string       `json:"rut_comprador"`
	Items        []ItemBoleta `json:"items"`
}

type AnularBoletaRequest struct {
	Motivo string `json:"motivo"`
}

type AnularBoletaResponse struct {
	Boleta                    Boleta `json:"boleta"`
	StockDevuelto             bool   `json:"stock_devuelto"`
	ReferenciaDevolucionStock string `json:"referencia_devolucion_stock,omitempty"`
	FechaAnulacion            string `json:"fecha_anulacion"`
}

type ProblemaRFC9457 struct {
	Type     string `json:"type"`
	Title    string `json:"title"`
	Status   int    `json:"status"`
	Detail   string `json:"detail"`
	Instance string `json:"instance"`
}
