import { useCallback, useEffect, useState } from "react";
import {
  anularBoletaApi,
  emitirBoletaApi,
  listarBoletasApi,
  type Boleta,
  type EmitirBoletaPayload,
} from "./gestor-boletas.api";

export function useGestorBoletas(apiBaseUrl: string) {
  const [boletas, setBoletas] = useState<Boleta[]>([]);
  const [filtroEstado, setFiltroEstado] = useState("");
  const [cargando, setCargando] = useState(false);
  const [errorGlobal, setErrorGlobal] = useState<string | null>(null);
  const [mensajeExito, setMensajeExito] = useState<string | null>(null);

  const [boletaSeleccionada, setBoletaSeleccionada] = useState<Boleta | null>(
    null,
  );
  const [procesando, setProcesando] = useState(false);

  const cargarBoletas = useCallback(async () => {
    setCargando(true);
    setErrorGlobal(null);
    try {
      const data = await listarBoletasApi(
        apiBaseUrl,
        filtroEstado || undefined,
      );
      setBoletas(data);
    } catch (e) {
      setErrorGlobal(
        e instanceof Error ? e.message : "Error al cargar boletas",
      );
    } finally {
      setCargando(false);
    }
  }, [apiBaseUrl, filtroEstado]);

  useEffect(() => {
    void cargarBoletas();
  }, [cargarBoletas]);

  const emitirBoleta = async (
    payload: EmitirBoletaPayload,
  ): Promise<boolean> => {
    setProcesando(true);
    setErrorGlobal(null);
    setMensajeExito(null);
    try {
      const creada = await emitirBoletaApi(
        apiBaseUrl,
        payload,
        crypto.randomUUID(),
      );
      setMensajeExito(`Boleta Folio #${creada.folio} emitida correctamente.`);
      await cargarBoletas();
      return true;
    } catch (e) {
      setErrorGlobal(e instanceof Error ? e.message : "Error al emitir boleta");
      return false;
    } finally {
      setProcesando(false);
    }
  };

  const anularBoleta = async (id: string, motivo: string): Promise<boolean> => {
    setProcesando(true);
    setErrorGlobal(null);
    setMensajeExito(null);
    try {
      const resp = await anularBoletaApi(
        apiBaseUrl,
        id,
        motivo,
        crypto.randomUUID(),
      );
      setBoletaSeleccionada(resp.boleta);
      setMensajeExito(
        `Boleta Folio #${resp.boleta.folio} anulada. Ref. stock: ${resp.referencia_devolucion_stock}`,
      );
      await cargarBoletas();
      return true;
    } catch (e) {
      setErrorGlobal(e instanceof Error ? e.message : "Error al anular boleta");
      return false;
    } finally {
      setProcesando(false);
    }
  };

  return {
    boletas,
    filtroEstado,
    setFiltroEstado,
    cargando,
    errorGlobal,
    mensajeExito,
    boletaSeleccionada,
    setBoletaSeleccionada,
    procesando,
    cargarBoletas,
    emitirBoleta,
    anularBoleta,
  };
}
