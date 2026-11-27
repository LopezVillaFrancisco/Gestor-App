import { useSuspenseQuery } from "@tanstack/react-query";
import { MoreHorizontal, Pencil, Receipt, Trash2 } from "lucide-react";
import { useMemo, useState } from "react";
import { EmptyState, ErrorState } from "@/components/feedback/states";
import { Money } from "@/components/finance/money";
import { NativeSelect } from "@/components/forms/field";
import { FormSheet } from "@/components/layout/form-sheet";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Skeleton } from "@/components/ui/skeleton";
import { useApiMutation } from "@/hooks/use-api-mutation";
import { formatDate, formatMoney, formatQty } from "@/lib/format";
import { cn } from "@/lib/utils";
import { deleteOperation, operationsQuery } from "../api";
import type { AssetDTO, OperationDTO } from "../types";
import { NewOperationButton } from "./new-operation-button";
import { OperationForm } from "./operation-form";

export function OperationsList({
  assets,
  brokers,
  assetId: fixedAssetId,
}: {
  assets: AssetDTO[];
  brokers: string[];
  assetId?: string;
}) {
  const [filter, setFilter] = useState(fixedAssetId ?? "");
  const [editing, setEditing] = useState<OperationDTO | null>(null);
  const [deleting, setDeleting] = useState<OperationDTO | null>(null);

  const q = useSuspenseQuery(operationsQuery(fixedAssetId));

  const del = useApiMutation(deleteOperation, {
    successMessage: "Operación eliminada",
    onSuccess: () => setDeleting(null),
  });

  const rows = useMemo(
    () => (filter ? q.data.filter((o) => o.assetId === filter) : q.data),
    [q.data, filter],
  );

  // Agrupar por mes para una lista más legible
  const groups = useMemo(() => {
    const m = new Map<string, OperationDTO[]>();
    for (const o of rows) {
      const k = o.date.slice(0, 7);
      m.set(k, [...(m.get(k) ?? []), o]);
    }
    return [...m.entries()];
  }, [rows]);

  if (q.isError) return <ErrorState onRetry={() => q.refetch()} />;

  return (
    <div>
      {!fixedAssetId ? (
        <div className="mb-4 max-w-xs">
          <label className="sr-only" htmlFor="op-filter">
            Filtrar por activo
          </label>
          <NativeSelect id="op-filter" value={filter} onChange={(e) => setFilter(e.target.value)}>
            <option value="">Todos los activos</option>
            {assets.map((a) => (
              <option key={a.id} value={a.id}>
                {a.symbol}
              </option>
            ))}
          </NativeSelect>
        </div>
      ) : null}

      {q.isFetching && q.data.length === 0 ? (
        <div className="grid gap-2">
          {Array.from({ length: 4 }).map((_, i) => (
            <Skeleton key={i} className="h-16 rounded-2xl" />
          ))}
        </div>
      ) : rows.length === 0 ? (
        <EmptyState
          icon={Receipt}
          title="Todavía no hay operaciones"
          description="Cada compra o venta que cargues aparece acá, con el dólar del día que usaste."
          action={
            <NewOperationButton
              assets={assets}
              brokers={brokers}
              defaultAssetId={fixedAssetId}
              label="Cargar operación"
            />
          }
        />
      ) : (
        <div className="grid gap-6">
          {groups.map(([month, ops]) => (
            <section key={month} aria-label={month}>
              <h3 className="mb-2 px-1 text-xs font-semibold tracking-wide text-muted-foreground uppercase">
                {new Intl.DateTimeFormat("es-AR", {
                  month: "long",
                  year: "numeric",
                  timeZone: "UTC",
                }).format(new Date(`${month}-01T00:00:00Z`))}
              </h3>
              <ul className="divide-y divide-border rounded-2xl border bg-card">
                {ops.map((o) => (
                  <li key={o.id} className="flex items-center gap-3 px-4 py-3">
                    <span
                      className={cn(
                        "grid size-10 shrink-0 place-items-center rounded-xl text-xs font-bold",
                        o.side === "BUY"
                          ? "bg-accent text-accent-foreground"
                          : "bg-warning-soft text-warning",
                      )}
                    >
                      {o.side === "BUY" ? "C" : "V"}
                      <span className="sr-only">{o.side === "BUY" ? "Compra" : "Venta"}</span>
                    </span>
                    <div className="min-w-0 flex-1">
                      <p className="font-semibold">
                        {o.side === "BUY" ? "Compra" : "Venta"} {o.symbol}
                      </p>
                      <p className="num truncate text-xs text-muted-foreground">
                        {formatDate(o.date)} · {formatQty(o.quantity)} ×{" "}
                        {formatMoney(o.price, o.currency)}
                        {o.broker ? ` · ${o.broker}` : ""}
                      </p>
                    </div>
                    <div className="text-right">
                      <p className="font-bold">
                        <Money value={o.totalUsd} currency="USD" />
                      </p>
                      <p className="num text-xs text-muted-foreground">
                        MEP {formatMoney(o.fxRate, "ARS", { decimals: 0 })}
                      </p>
                    </div>
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button
                          variant="ghost"
                          size="icon"
                          aria-label={`Acciones para ${o.side === "BUY" ? "compra" : "venta"} de ${o.symbol} del ${formatDate(o.date)}`}
                        >
                          <MoreHorizontal aria-hidden />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end">
                        <DropdownMenuItem onSelect={() => setEditing(o)}>
                          <Pencil aria-hidden /> Editar
                        </DropdownMenuItem>
                        <DropdownMenuItem variant="destructive" onSelect={() => setDeleting(o)}>
                          <Trash2 aria-hidden /> Eliminar
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  </li>
                ))}
              </ul>
            </section>
          ))}
        </div>
      )}

      <FormSheet
        open={Boolean(editing)}
        onOpenChange={(o) => !o && setEditing(null)}
        title="Editar operación"
      >
        {editing ? (
          <OperationForm
            assets={assets}
            brokers={brokers}
            initial={editing}
            onDone={() => setEditing(null)}
          />
        ) : null}
      </FormSheet>

      <AlertDialog open={Boolean(deleting)} onOpenChange={(o) => !o && setDeleting(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>¿Eliminar esta operación?</AlertDialogTitle>
            <AlertDialogDescription>
              {deleting
                ? `${deleting.side === "BUY" ? "Compra" : "Venta"} de ${formatQty(deleting.quantity)} ${deleting.symbol} del ${formatDate(deleting.date)}. Se recalculan tu costo promedio y resultados. No se puede deshacer.`
                : null}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancelar</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              disabled={del.isPending}
              onClick={(e) => {
                e.preventDefault();
                if (deleting) del.mutate({ id: deleting.id });
              }}
            >
              {del.isPending ? "Eliminando…" : "Eliminar"}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}
