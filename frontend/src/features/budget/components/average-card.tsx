import { Info } from "lucide-react";
import { useState } from "react";
import { Section } from "@/components/layout/section";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useApiMutation } from "@/hooks/use-api-mutation";
import { formatMoney, formatShortMonth } from "@/lib/format";
import { saveBudgetSettings } from "../api";
import type { BudgetDTO } from "../types";

/** Promedio de gastos de los últimos N meses (la base del colchón y de cuánto se puede invertir). */
export function AverageCard({ b }: { b: BudgetDTO }) {
  const [editing, setEditing] = useState(false);
  const [n, setN] = useState(String(b.average.window));
  const save = useApiMutation(saveBudgetSettings, {
    successMessage: "Ventana actualizada",
    onSuccess: () => setEditing(false),
  });
  const months = b.average.months;

  return (
    <Section
      id="promedio"
      title="Gasto mensual promedio"
      description={`Últimos ${b.average.window} meses completos`}
      action={
        <Button variant="ghost" size="sm" onClick={() => setEditing((e) => !e)}>
          {editing ? "Cancelar" : "Cambiar N"}
        </Button>
      }
    >
      {months.length ? (
        <>
          <p className="num text-2xl font-bold tracking-tight">
            {formatMoney(b.average.avgUsd, "USD")}
          </p>
          <p className="num text-sm text-muted-foreground">
            ≈ {formatMoney(b.average.avgArs, "ARS", { decimals: 0 })} nominales
          </p>
          <p className="mt-3 flex items-start gap-1.5 text-xs text-muted-foreground">
            <Info aria-hidden className="mt-0.5 size-3.5 shrink-0" />
            {months.length === 1 && months[0] === b.currentMonth
              ? "Estimación con el mes en curso: todavía no hay meses completos."
              : `Basado en ${months.length} ${months.length === 1 ? "mes" : "meses"} con datos (${months.map(formatShortMonth).join(", ")}). Se promedia en USD para que la inflación no lo distorsione.`}
          </p>
        </>
      ) : (
        <p className="text-sm text-muted-foreground">
          Todavía no hay gastos cargados. Los primeros meses sirven para medir cuánto gastás antes
          de decidir cuánto invertir.
        </p>
      )}
      {editing ? (
        <form
          className="mt-4 flex items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate({ avgMonthsWindow: n });
          }}
        >
          <label className="grid flex-1 gap-1.5 text-label" htmlFor="avg-n">
            Cantidad de meses (1 a 24)
            <Input
              id="avg-n"
              inputMode="numeric"
              value={n}
              onChange={(e) => setN(e.target.value)}
              className="num"
            />
          </label>
          <Button type="submit" disabled={save.isPending}>
            Guardar
          </Button>
        </form>
      ) : null}
      {save.error ? (
        <p className="mt-2 text-xs font-medium text-loss">{save.error.message}</p>
      ) : null}
    </Section>
  );
}
