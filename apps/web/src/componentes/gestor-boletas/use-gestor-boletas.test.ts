import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "./gestor-boletas.api";
import { useGestorBoletas } from "./use-gestor-boletas";

vi.mock("./gestor-boletas.api", () => ({
  listarBoletasApi: vi.fn(),
  emitirBoletaApi: vi.fn(),
  anularBoletaApi: vi.fn(),
}));

const boletaMock: api.Boleta = {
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

describe("useGestorBoletas", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.spyOn(crypto, "randomUUID").mockReturnValue(
      "00000000-0000-4000-8000-000000000001",
    );
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("carga boletas automáticamente al montar", async () => {
    vi.mocked(api.listarBoletasApi).mockResolvedValue([boletaMock]);

    const { result } = renderHook(() => useGestorBoletas("/api"));

    await waitFor(() => {
      expect(result.current.cargando).toBe(false);
    });

    expect(api.listarBoletasApi).toHaveBeenCalledWith("/api", undefined);
    expect(result.current.boletas).toEqual([boletaMock]);
    expect(result.current.errorGlobal).toBeNull();
  });

  it("maneja errores al cargar boletas", async () => {
    vi.mocked(api.listarBoletasApi).mockRejectedValue(
      new Error("Fallo de red"),
    );

    const { result } = renderHook(() => useGestorBoletas("/api"));

    await waitFor(() => {
      expect(result.current.cargando).toBe(false);
    });

    expect(result.current.errorGlobal).toBe("Fallo de red");
  });

  it("recarga boletas cuando cambia filtroEstado", async () => {
    vi.mocked(api.listarBoletasApi).mockResolvedValue([boletaMock]);

    const { result } = renderHook(() => useGestorBoletas("/api"));

    await waitFor(() => expect(result.current.cargando).toBe(false));

    act(() => {
      result.current.setFiltroEstado("ANULADA");
    });

    await waitFor(() => {
      expect(api.listarBoletasApi).toHaveBeenCalledWith("/api", "ANULADA");
    });
  });

  it("emite una boleta correctamente y recarga la lista", async () => {
    vi.mocked(api.listarBoletasApi).mockResolvedValue([boletaMock]);
    vi.mocked(api.emitirBoletaApi).mockResolvedValue(boletaMock);

    const { result } = renderHook(() => useGestorBoletas("/api"));
    await waitFor(() => expect(result.current.cargando).toBe(false));

    let ok = false;
    await act(async () => {
      ok = await result.current.emitirBoleta({
        venta_id: "venta-1",
        rut_comprador: "12345678-9",
        items: boletaMock.items,
      });
    });

    expect(ok).toBe(true);
    expect(api.emitirBoletaApi).toHaveBeenCalledWith(
      "/api",
      {
        venta_id: "venta-1",
        rut_comprador: "12345678-9",
        items: boletaMock.items,
      },
      "00000000-0000-4000-8000-000000000001",
    );
    expect(result.current.mensajeExito).toContain("Boleta Folio #1001");
    expect(result.current.procesando).toBe(false);
  });

  it("maneja error al emitir boleta", async () => {
    vi.mocked(api.listarBoletasApi).mockResolvedValue([]);
    vi.mocked(api.emitirBoletaApi).mockRejectedValue(
      new Error("Error al emitir"),
    );

    const { result } = renderHook(() => useGestorBoletas("/api"));
    await waitFor(() => expect(result.current.cargando).toBe(false));

    let ok = true;
    await act(async () => {
      ok = await result.current.emitirBoleta({
        venta_id: "v1",
        rut_comprador: "1-9",
        items: [],
      });
    });

    expect(ok).toBe(false);
    expect(result.current.errorGlobal).toBe("Error al emitir");
    expect(result.current.procesando).toBe(false);
  });

  it("anula una boleta correctamente y actualiza boletaSeleccionada", async () => {
    const boletaAnulada: api.Boleta = { ...boletaMock, estado: "ANULADA" };
    vi.mocked(api.listarBoletasApi).mockResolvedValue([boletaAnulada]);
    vi.mocked(api.anularBoletaApi).mockResolvedValue({
      boleta: boletaAnulada,
      stock_devuelto: true,
      referencia_devolucion_stock: "dev-99",
      fecha_anulacion: "2026-12-01T12:00:00Z",
    });

    const { result } = renderHook(() => useGestorBoletas("/api"));
    await waitFor(() => expect(result.current.cargando).toBe(false));

    let ok = false;
    await act(async () => {
      ok = await result.current.anularBoleta("bol-1", "Error de cobro");
    });

    expect(ok).toBe(true);
    expect(result.current.boletaSeleccionada).toEqual(boletaAnulada);
    expect(result.current.mensajeExito).toContain("dev-99");
    expect(result.current.procesando).toBe(false);
  });

  it("maneja error al anular boleta", async () => {
    vi.mocked(api.listarBoletasApi).mockResolvedValue([boletaMock]);
    vi.mocked(api.anularBoletaApi).mockRejectedValue(
      new Error("No se pudo anular"),
    );

    const { result } = renderHook(() => useGestorBoletas("/api"));
    await waitFor(() => expect(result.current.cargando).toBe(false));

    let ok = true;
    await act(async () => {
      ok = await result.current.anularBoleta("bol-1", "Motivo");
    });

    expect(ok).toBe(false);
    expect(result.current.errorGlobal).toBe("No se pudo anular");
    expect(result.current.procesando).toBe(false);
  });
});
