import { afterEach, describe, expect, it, vi } from "vitest";
import {
  anularBoletaApi,
  emitirBoletaApi,
  listarBoletasApi,
  type AnularBoletaResponse,
  type Boleta,
} from "./gestor-boletas.api";

const boletaMock: Boleta = {
  id: "bol-1",
  folio: 1001,
  venta_id: "venta-1",
  rut_comprador: "12345678-9",
  estado: "EMITIDA",
  monto_neto: 1000,
  monto_iva: 190,
  monto_total: 1190,
  fecha_emision: "2026-12-01T10:00:00Z",
  items: [
    {
      producto_id: "prod-1",
      nombre_producto: "Teclado",
      cantidad: 1,
      precio_unitario: 1000,
      subtotal: 1000,
    },
  ],
};

describe("gestor-boletas.api", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  describe("listarBoletasApi", () => {
    it("lista boletas sin filtro de estado", async () => {
      const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue({
        ok: true,
        json: async () => [boletaMock],
      } as Response);

      const resultado = await listarBoletasApi("/api");

      expect(fetchMock).toHaveBeenCalledWith("/api/boletas");
      expect(resultado).toEqual([boletaMock]);
    });

    it("lista boletas filtrando por estado", async () => {
      const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue({
        ok: true,
        json: async () => [boletaMock],
      } as Response);

      await listarBoletasApi("/api", "EMITIDA");

      expect(fetchMock).toHaveBeenCalledWith("/api/boletas?estado=EMITIDA");
    });

    it("lanza error con detail de RFC9457", async () => {
      vi.spyOn(globalThis, "fetch").mockResolvedValue({
        ok: false,
        status: 400,
        json: async () => ({ detail: "Estado inválido" }),
      } as Response);

      await expect(listarBoletasApi("/api", "MALO")).rejects.toThrow(
        "Estado inválido",
      );
    });

    it("lanza error con title si no viene detail", async () => {
      vi.spyOn(globalThis, "fetch").mockResolvedValue({
        ok: false,
        status: 404,
        json: async () => ({ title: "No encontrado" }),
      } as Response);

      await expect(listarBoletasApi("/api")).rejects.toThrow("No encontrado");
    });

    it("lanza error HTTP genérico si el JSON no tiene detail ni title", async () => {
      vi.spyOn(globalThis, "fetch").mockResolvedValue({
        ok: false,
        status: 500,
        json: async () => ({}),
      } as Response);

      await expect(listarBoletasApi("/api")).rejects.toThrow("Error HTTP 500");
    });

    it("lanza error HTTP genérico si la respuesta no es JSON válido", async () => {
      vi.spyOn(globalThis, "fetch").mockResolvedValue({
        ok: false,
        status: 502,
        json: async () => {
          throw new Error("invalid json");
        },
      } as unknown as Response);

      await expect(listarBoletasApi("/api")).rejects.toThrow("Error HTTP 502");
    });
  });

  describe("emitirBoletaApi", () => {
    it("envía POST con Idempotency-Key y retorna la boleta", async () => {
      const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue({
        ok: true,
        json: async () => boletaMock,
      } as Response);

      const payload = {
        venta_id: "venta-1",
        rut_comprador: "12345678-9",
        items: boletaMock.items,
      };

      const resultado = await emitirBoletaApi("/api", payload, "key-123");

      expect(fetchMock).toHaveBeenCalledWith("/api/boletas", {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "Idempotency-Key": "key-123",
        },
        body: JSON.stringify(payload),
      });
      expect(resultado).toEqual(boletaMock);
    });

    it("lanza error si falla la emisión", async () => {
      vi.spyOn(globalThis, "fetch").mockResolvedValue({
        ok: false,
        status: 409,
        json: async () => ({ detail: "Idempotency-Key duplicada" }),
      } as Response);

      await expect(
        emitirBoletaApi(
          "/api",
          { venta_id: "v1", rut_comprador: "1-9", items: [] },
          "key-123",
        ),
      ).rejects.toThrow("Idempotency-Key duplicada");
    });
  });

  describe("anularBoletaApi", () => {
    it("envía POST de anulación y retorna la respuesta", async () => {
      const respuestaMock: AnularBoletaResponse = {
        boleta: { ...boletaMock, estado: "ANULADA" },
        stock_devuelto: true,
        referencia_devolucion_stock: "dev-1",
        fecha_anulacion: "2026-12-01T12:00:00Z",
      };

      const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue({
        ok: true,
        json: async () => respuestaMock,
      } as Response);

      const resultado = await anularBoletaApi(
        "/api",
        "bol-1",
        "Error en cobro",
        "key-anular-1",
      );

      expect(fetchMock).toHaveBeenCalledWith("/api/boletas/bol-1/anulacion", {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "Idempotency-Key": "key-anular-1",
        },
        body: JSON.stringify({ motivo: "Error en cobro" }),
      });
      expect(resultado).toEqual(respuestaMock);
    });

    it("lanza error si falla la anulación", async () => {
      vi.spyOn(globalThis, "fetch").mockResolvedValue({
        ok: false,
        status: 502,
        json: async () => ({ detail: "Servicio de stock no disponible" }),
      } as Response);

      await expect(
        anularBoletaApi("/api", "bol-1", "Motivo", "key-anular-1"),
      ).rejects.toThrow("Servicio de stock no disponible");
    });
  });
});
