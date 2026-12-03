import { useState, type FormEvent } from "react";
import { useGestorBoletas } from "./use-gestor-boletas";

export interface GestorBoletasProps {
  apiBaseUrl: string;
}

const formatoPesos = (valor: number) =>
  new Intl.NumberFormat("es-CL", { style: "currency", currency: "CLP" }).format(
    valor,
  );

const formatoFecha = (iso?: string | null) =>
  iso
    ? new Date(iso).toLocaleString("es-CL", {
        dateStyle: "short",
        timeStyle: "short",
      })
    : "—";

export function GestorBoletas({ apiBaseUrl }: GestorBoletasProps) {
  const {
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
  } = useGestorBoletas(apiBaseUrl);

  const [mostrarForm, setMostrarForm] = useState(false);
  const [ventaId, setVentaId] = useState<string>(() => crypto.randomUUID());
  const [rutComprador, setRutComprador] = useState("12345678-5");
  const [nombreProducto, setNombreProducto] = useState('Monitor IPS 27"');
  const [cantidad, setCantidad] = useState(1);
  const [precioUnitario, setPrecioUnitario] = useState(180000);
  const [motivoAnulacion, setMotivoAnulacion] = useState("");

  const handleEmitir = async (e: FormEvent) => {
    e.preventDefault();
    const ok = await emitirBoleta({
      venta_id: ventaId.trim(),
      rut_comprador: rutComprador.trim(),
      items: [
        {
          producto_id: crypto.randomUUID(),
          nombre_producto: nombreProducto.trim(),
          cantidad: Number(cantidad),
          precio_unitario: Number(precioUnitario),
        },
      ],
    });
    if (ok) {
      setMostrarForm(false);
      setVentaId(crypto.randomUUID());
    }
  };

  const handleAnular = async (e: FormEvent) => {
    e.preventDefault();
    if (!boletaSeleccionada) return;
    const ok = await anularBoleta(boletaSeleccionada.id, motivoAnulacion);
    if (ok) setMotivoAnulacion("");
  };

  return (
    <div className="mx-auto max-w-5xl space-y-6 p-6">
      <header className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold text-slate-900">
            Microservicio de Boletas
          </h1>
          <p className="text-sm text-slate-500">
            Emisión electrónica, consulta de folios y anulación con devolución
            de stock
          </p>
        </div>
        <button
          type="button"
          onClick={() => setMostrarForm((v) => !v)}
          className="rounded-lg bg-blue-600 px-4 py-2 text-sm font-semibold text-white hover:bg-blue-700"
        >
          {mostrarForm ? "Cerrar formulario" : "+ Emitir Boleta"}
        </button>
      </header>

      {mensajeExito && (
        <div className="rounded-lg border border-green-300 bg-green-50 p-3 text-sm text-green-800">
          {mensajeExito}
        </div>
      )}
      {errorGlobal && (
        <div className="rounded-lg border border-red-300 bg-red-50 p-3 text-sm text-red-800">
          {errorGlobal}
        </div>
      )}

      {mostrarForm && (
        <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
          <h2 className="mb-4 text-lg font-semibold">Emitir Nueva Boleta</h2>
          <form onSubmit={handleEmitir} className="space-y-4">
            <div className="grid gap-4 sm:grid-cols-2">
              <label className="block text-sm font-medium">
                ID de Venta (UUID)
                <input
                  value={ventaId}
                  onChange={(e) => setVentaId(e.target.value)}
                  required
                  className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm"
                />
              </label>
              <label className="block text-sm font-medium">
                RUT Comprador
                <input
                  value={rutComprador}
                  onChange={(e) => setRutComprador(e.target.value)}
                  className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm"
                />
              </label>
            </div>
            <div className="grid gap-4 sm:grid-cols-3">
              <label className="block text-sm font-medium">
                Producto
                <input
                  value={nombreProducto}
                  onChange={(e) => setNombreProducto(e.target.value)}
                  required
                  className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm"
                />
              </label>
              <label className="block text-sm font-medium">
                Cantidad
                <input
                  type="number"
                  min={1}
                  value={cantidad}
                  onChange={(e) => setCantidad(Number(e.target.value))}
                  required
                  className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm"
                />
              </label>
              <label className="block text-sm font-medium">
                Precio Unitario (CLP)
                <input
                  type="number"
                  min={1}
                  value={precioUnitario}
                  onChange={(e) => setPrecioUnitario(Number(e.target.value))}
                  required
                  className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm"
                />
              </label>
            </div>
            <div className="flex items-center justify-end gap-4">
              <span className="text-sm font-medium">
                Total:{" "}
                <strong>{formatoPesos(cantidad * precioUnitario)}</strong>
              </span>
              <button
                type="submit"
                disabled={procesando}
                className="rounded-lg bg-blue-600 px-4 py-2 text-sm font-semibold text-white hover:bg-blue-700 disabled:opacity-50"
              >
                {procesando ? "Emitiendo..." : "Confirmar Emisión"}
              </button>
            </div>
          </form>
        </section>
      )}

      <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-xs">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
          <h2 className="text-lg font-semibold">Boletas Registradas</h2>
          <div className="flex items-center gap-2">
            <select
              value={filtroEstado}
              onChange={(e) => setFiltroEstado(e.target.value)}
              className="rounded-md border border-slate-300 px-3 py-1.5 text-sm"
            >
              <option value="">Todas</option>
              <option value="EMITIDA">Emitidas</option>
              <option value="ANULADA">Anuladas</option>
            </select>
            <button
              type="button"
              onClick={() => void cargarBoletas()}
              className="rounded-md bg-slate-100 px-3 py-1.5 text-sm font-medium hover:bg-slate-200"
            >
              Actualizar
            </button>
          </div>
        </div>

        {cargando ? (
          <p className="py-8 text-center text-sm text-slate-500">
            Cargando boletas...
          </p>
        ) : boletas.length === 0 ? (
          <p className="py-8 text-center text-sm text-slate-500">
            No hay boletas registradas para este filtro.
          </p>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-slate-200 bg-slate-50 text-slate-600">
                <tr>
                  <th className="px-3 py-2">Folio</th>
                  <th className="px-3 py-2">RUT</th>
                  <th className="px-3 py-2">Fecha</th>
                  <th className="px-3 py-2">Neto</th>
                  <th className="px-3 py-2">IVA</th>
                  <th className="px-3 py-2">Total</th>
                  <th className="px-3 py-2">Estado</th>
                  <th className="px-3 py-2">Acción</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {boletas.map((b) => (
                  <tr key={b.id} className="hover:bg-slate-50">
                    <td className="px-3 py-2 font-semibold">#{b.folio}</td>
                    <td className="px-3 py-2">{b.rut_comprador || "—"}</td>
                    <td className="px-3 py-2">
                      {formatoFecha(b.fecha_emision)}
                    </td>
                    <td className="px-3 py-2">{formatoPesos(b.monto_neto)}</td>
                    <td className="px-3 py-2">{formatoPesos(b.monto_iva)}</td>
                    <td className="px-3 py-2 font-semibold">
                      {formatoPesos(b.monto_total)}
                    </td>
                    <td className="px-3 py-2">
                      <span
                        className={`rounded-full px-2.5 py-0.5 text-xs font-semibold ${
                          b.estado === "EMITIDA"
                            ? "bg-green-100 text-green-800"
                            : "bg-red-100 text-red-800"
                        }`}
                      >
                        {b.estado}
                      </span>
                    </td>
                    <td className="px-3 py-2">
                      <button
                        type="button"
                        onClick={() => {
                          setBoletaSeleccionada(b);
                          setMotivoAnulacion("");
                        }}
                        className="rounded-md bg-slate-100 px-2.5 py-1 text-xs font-medium hover:bg-slate-200"
                      >
                        Ver / Anular
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      {boletaSeleccionada && (
        <section className="rounded-xl border-l-4 border-blue-600 bg-white p-5 shadow-xs">
          <div className="mb-3 flex items-center justify-between">
            <h2 className="text-lg font-semibold">
              Detalle Boleta Folio #{boletaSeleccionada.folio}
            </h2>
            <button
              type="button"
              onClick={() => setBoletaSeleccionada(null)}
              className="rounded-md bg-slate-100 px-3 py-1 text-xs font-medium hover:bg-slate-200"
            >
              Cerrar
            </button>
          </div>
          <p className="mb-3 text-xs text-slate-500">
            ID: <code>{boletaSeleccionada.id}</code> | Venta:{" "}
            <code>{boletaSeleccionada.venta_id}</code>
          </p>

          {boletaSeleccionada.estado === "ANULADA" ? (
            <div className="rounded-lg bg-red-50 p-3 text-sm text-red-800">
              <p>
                <strong>Anulada el:</strong>{" "}
                {formatoFecha(boletaSeleccionada.fecha_anulacion)}
              </p>
              <p>
                <strong>Motivo:</strong> {boletaSeleccionada.motivo_anulacion}
              </p>
            </div>
          ) : (
            <form onSubmit={handleAnular} className="mt-4 flex flex-wrap gap-2">
              <input
                value={motivoAnulacion}
                onChange={(e) => setMotivoAnulacion(e.target.value)}
                placeholder="Motivo de anulación (mínimo 5 caracteres)..."
                required
                minLength={5}
                className="min-w-64 flex-1 rounded-md border border-slate-300 px-3 py-2 text-sm"
              />
              <button
                type="submit"
                disabled={procesando}
                className="rounded-lg bg-red-600 px-4 py-2 text-sm font-semibold text-white hover:bg-red-700 disabled:opacity-50"
              >
                {procesando ? "Anulando..." : "Anular Boleta"}
              </button>
            </form>
          )}
        </section>
      )}
    </div>
  );
}
