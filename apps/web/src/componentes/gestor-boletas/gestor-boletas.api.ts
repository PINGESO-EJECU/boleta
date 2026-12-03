export interface ItemBoleta {
  producto_id: string;
  nombre_producto: string;
  cantidad: number;
  precio_unitario: number;
  subtotal?: number;
}

export interface Boleta {
  id: string;
  folio: number;
  venta_id: string;
  rut_comprador?: string;
  estado: "EMITIDA" | "ANULADA";
  monto_neto: number;
  monto_iva: number;
  monto_total: number;
  fecha_emision: string;
  fecha_anulacion?: string | null;
  motivo_anulacion?: string | null;
  items: ItemBoleta[];
}

export interface EmitirBoletaPayload {
  venta_id: string;
  rut_comprador: string;
  items: ItemBoleta[];
}

export interface AnularBoletaResponse {
  boleta: Boleta;
  stock_devuelto: boolean;
  referencia_devolucion_stock: string;
  fecha_anulacion: string;
}

async function extraerErrorRFC9457(respuesta: Response): Promise<string> {
  try {
    const data = (await respuesta.json()) as {
      detail?: string;
      title?: string;
    };
    return data.detail || data.title || `Error HTTP ${respuesta.status}`;
  } catch {
    return `Error HTTP ${respuesta.status}`;
  }
}

export async function listarBoletasApi(
  apiBaseUrl: string,
  estado?: string,
): Promise<Boleta[]> {
  const query = estado ? `?estado=${encodeURIComponent(estado)}` : "";
  const res = await fetch(`${apiBaseUrl}/boletas${query}`);
  if (!res.ok) throw new Error(await extraerErrorRFC9457(res));
  return (await res.json()) as Boleta[];
}

export async function emitirBoletaApi(
  apiBaseUrl: string,
  payload: EmitirBoletaPayload,
  idempotencyKey: string,
): Promise<Boleta> {
  const res = await fetch(`${apiBaseUrl}/boletas`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "Idempotency-Key": idempotencyKey,
    },
    body: JSON.stringify(payload),
  });
  if (!res.ok) throw new Error(await extraerErrorRFC9457(res));
  return (await res.json()) as Boleta;
}

export async function anularBoletaApi(
  apiBaseUrl: string,
  boletaId: string,
  motivo: string,
  idempotencyKey: string,
): Promise<AnularBoletaResponse> {
  const res = await fetch(`${apiBaseUrl}/boletas/${boletaId}/anulacion`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "Idempotency-Key": idempotencyKey,
    },
    body: JSON.stringify({ motivo }),
  });
  if (!res.ok) throw new Error(await extraerErrorRFC9457(res));
  return (await res.json()) as AnularBoletaResponse;
}
