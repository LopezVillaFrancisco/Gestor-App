import { MoreHorizontal, Pencil, ReceiptText, Trash2 } from "lucide-react";
import { useMemo, useState } from "react";
import { EmptyState } from "@/components/feedback/states";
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
import { useApiMutation } from "@/hooks/use-api-mutation";
import { formatDate, formatMoney } from "@/lib/format";
import { cn } from "@/lib/utils";
import { deleteEntry } from "../api";
import type { CategoryDTO, EntryDTO } from "../types";
import { EntryForm } from "./entry-form";

export function EntriesList({
  entries,
  categories,
  onAdd,
}: {
  entries: EntryDTO[];
  categories: CategoryDTO[];
  onAdd: () => void;
}) {
  const [editing, setEditing] = useState<EntryDTO | null>(null);
  const [deleting, setDeleting] = useState<EntryDTO | null>(null);
  const del = useApiMutation(deleteEntry, {
    successMessage: "Movimiento eliminado",
    onSuccess: () => setDeleting(null),
  });
  const cat = (id: string) => categories.find((c) => c.id === id);

  const byDay = useMemo(() => {
    const m = new Map<string, EntryDTO[]>();
    for (const e of entries) m.set(e.date, [...(m.get(e.date) ?? []), e]);
    return [...m.entries()];
  }, [entries]);

  if (entries.length === 0) {
    return (
      <EmptyState
        icon={ReceiptText}
        title="Cargá tu primer movimiento del mes"
        description="Anotá ingresos y gastos para ver cuánto ahorrás y cuánto te conviene invertir."
        action={<Button onClick={onAdd}>Cargar movimiento</Button>}
      />
    );
  }

  return (
    <>
      <div className="grid gap-5">
        {byDay.map(([day, items]) => (
          <section key={day} aria-label={formatDate(day)}>
            <h3 className="mb-1.5 px-1 text-xs font-semibold text-muted-foreground">
              {formatDate(day)}
            </h3>
            <ul className="divide-y divide-border rounded-2xl border bg-card">
              {items.map((e) => {
                const c = cat(e.categoryId);
                const income = e.kind === "INCOME";
                return (
                  <li key={e.id} className="flex items-center gap-3 px-4 py-3">
                    <span
                      aria-hidden
                      className="grid size-10 shrink-0 place-items-center rounded-xl text-xs font-bold"
                      style={{
                        background: `color-mix(in oklab, ${c?.color ?? "#888"} 18%, transparent)`,
                      }}
                    >
                      {c?.name.slice(0, 2).toUpperCase()}
                    </span>
                    <div className="min-w-0 flex-1">
                      <p className="truncate font-semibold">{c?.name ?? "Sin categoría"}</p>
                      {e.note ? (
                        <p className="truncate text-xs text-muted-foreground">{e.note}</p>
                      ) : null}
                    </div>
                    <div className="text-right">
                      <p className={cn("num font-bold", income ? "text-gain" : "text-foreground")}>
                        {income ? "+" : "−"}
                        {formatMoney(e.amount, e.currency, {
                          decimals: e.currency === "ARS" ? 0 : 2,
                        }).replace("−", "")}
                        <span className="sr-only">{income ? " (ingreso)" : " (gasto)"}</span>
                      </p>
                      <p className="num text-xs text-muted-foreground">
                        {e.currency === "ARS"
                          ? formatMoney(e.amountUsd, "USD")
                          : formatMoney(e.amountArs, "ARS", { decimals: 0 })}
                      </p>
                    </div>
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button
                          variant="ghost"
                          size="icon"
                          aria-label={`Acciones para ${c?.name ?? "movimiento"} del ${formatDate(e.date)}`}
                        >
                          <MoreHorizontal aria-hidden />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end">
                        <DropdownMenuItem onSelect={() => setEditing(e)}>
                          <Pencil aria-hidden /> Editar
                        </DropdownMenuItem>
                        <DropdownMenuItem variant="destructive" onSelect={() => setDeleting(e)}>
                          <Trash2 aria-hidden /> Eliminar
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  </li>
                );
              })}
            </ul>
          </section>
        ))}
      </div>

      <FormSheet
        open={Boolean(editing)}
        onOpenChange={(o) => !o && setEditing(null)}
        title="Editar movimiento"
      >
        {editing ? (
          <EntryForm categories={categories} initial={editing} onDone={() => setEditing(null)} />
        ) : null}
      </FormSheet>

      <AlertDialog open={Boolean(deleting)} onOpenChange={(o) => !o && setDeleting(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>¿Eliminar este movimiento?</AlertDialogTitle>
            <AlertDialogDescription>
              {deleting
                ? `${cat(deleting.categoryId)?.name ?? "Movimiento"} por ${formatMoney(deleting.amount, deleting.currency)} del ${formatDate(deleting.date)}. No se puede deshacer.`
                : null}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancelar</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              disabled={del.isPending}
              onClick={(ev) => {
                ev.preventDefault();
                if (deleting) del.mutate({ id: deleting.id });
              }}
            >
              {del.isPending ? "Eliminando…" : "Eliminar"}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}
