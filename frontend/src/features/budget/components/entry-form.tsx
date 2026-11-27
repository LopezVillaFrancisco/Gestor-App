import { useQuery } from "@tanstack/react-query";
import { motion } from "framer-motion";
import { Check, Loader2 } from "lucide-react";
import { useState } from "react";
import { Field, NativeSelect, Segmented } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { fxForDate } from "@/features/investments/api";
import { ApiError, useApiMutation } from "@/hooks/use-api-mutation";
import { todayAR } from "@/lib/dates";
import { formatMoney } from "@/lib/format";
import { normalizeAmount, parseAmount } from "@/lib/parse";
import { cn } from "@/lib/utils";
import { saveEntry } from "../api";
import type { CategoryDTO, EntryDTO } from "../types";

export function EntryForm({
  categories,
  initial,
  defaultKind = "EXPENSE",
  defaultDate,
  onDone,
}: {
  categories: CategoryDTO[];
  initial?: EntryDTO;
  defaultKind?: "INCOME" | "EXPENSE";
  defaultDate?: string;
  onDone: () => void;
}) {
  const [kind, setKind] = useState<"INCOME" | "EXPENSE">(initial?.kind ?? defaultKind);
  const available = categories.filter(
    (c) => c.kind === kind && (!c.archived || c.id === initial?.categoryId),
  );
  const [v, setV] = useState({
    date: initial?.date ?? defaultDate ?? todayAR(),
    amount: initial?.amount ?? "",
    currency: (initial?.currency ?? "ARS") as "ARS" | "USD",
    categoryId: initial?.categoryId ?? available[0]?.id ?? "",
    note: initial?.note ?? "",
  });
  const set = <K extends keyof typeof v>(k: K, val: (typeof v)[K]) =>
    setV((s) => ({ ...s, [k]: val }));

  const fx = useQuery({
    queryKey: ["fx", "MEP", v.date],
    queryFn: () => fxForDate(v.date),
    enabled: /^\d{4}-\d{2}-\d{2}$/.test(v.date),
    staleTime: Infinity,
  });

  const save = useApiMutation(saveEntry, {
    successMessage: initial
      ? "Movimiento actualizado"
      : kind === "INCOME"
        ? "Ingreso guardado"
        : "Gasto guardado",
    onSuccess: () => setTimeout(onDone, 450),
  });
  const fe = save.error instanceof ApiError ? (save.error.fieldErrors ?? {}) : {};

  const amountNum = parseAmount(v.amount) ?? 0;
  const rate = Number(fx.data?.rate ?? 0);
  const other =
    amountNum > 0 && rate > 0 ? (v.currency === "ARS" ? amountNum / rate : amountNum * rate) : null;

  return (
    <form
      noValidate
      className="grid gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate({
          ...(initial ? { id: initial.id } : {}),
          ...v,
          amount: normalizeAmount(v.amount),
          fxRate:
            initial && initial.date === v.date && initial.currency === v.currency
              ? initial.fxRate
              : (fx.data?.rate ?? ""),
        });
      }}
    >
      <Segmented
        name="Tipo de movimiento"
        value={kind}
        onChange={(k) => {
          setKind(k);
          set("categoryId", categories.find((c) => c.kind === k && !c.archived)?.id ?? "");
        }}
        options={[
          { value: "EXPENSE", label: "Gasto" },
          { value: "INCOME", label: "Ingreso" },
        ]}
      />

      <Field label={`Monto (${v.currency})`} error={fe.amount?.[0]}>
        {(f) => (
          <div className="relative">
            <Input
              {...f}
              inputMode="decimal"
              autoFocus={!initial}
              placeholder="0"
              value={v.amount}
              onChange={(e) => set("amount", e.target.value)}
              className={cn(
                "num h-14 pr-24 text-2xl font-bold",
                kind === "INCOME" ? "text-gain" : "text-foreground",
              )}
            />
            <Segmented
              name="Moneda"
              value={v.currency}
              onChange={(c) => set("currency", c)}
              options={[
                { value: "ARS", label: "ARS" },
                { value: "USD", label: "USD" },
              ]}
              className="absolute top-1/2 right-2 w-20 -translate-y-1/2 [&_button]:h-8 [&_button]:text-xs"
            />
          </div>
        )}
      </Field>
      {other ? (
        <p className="num -mt-2 text-xs text-muted-foreground">
          ≈ {formatMoney(other, v.currency === "ARS" ? "USD" : "ARS")} al MEP{" "}
          {formatMoney(rate, "ARS")}
        </p>
      ) : null}

      <fieldset>
        <legend className="mb-2 text-label">Categoría</legend>
        {fe.categoryId ? (
          <p className="mb-2 text-xs font-medium text-loss">{fe.categoryId[0]}</p>
        ) : null}
        <div className="flex flex-wrap gap-2">
          {available.map((c) => {
            const active = v.categoryId === c.id;
            return (
              <button
                key={c.id}
                type="button"
                aria-pressed={active}
                onClick={() => set("categoryId", c.id)}
                className={cn(
                  "inline-flex h-9 items-center gap-1.5 rounded-full border px-3 text-sm font-semibold transition-colors",
                  active
                    ? "border-primary bg-accent text-accent-foreground"
                    : "bg-card hover:border-foreground/30",
                )}
              >
                <span aria-hidden className="size-2 rounded-full" style={{ background: c.color }} />
                {c.name}
              </button>
            );
          })}
        </div>
      </fieldset>

      <div className="grid grid-cols-2 gap-3">
        <Field label="Fecha" error={fe.date?.[0]}>
          {(f) => (
            <Input
              {...f}
              type="date"
              value={v.date}
              onChange={(e) => set("date", e.target.value)}
            />
          )}
        </Field>
        <Field label="Nota" error={fe.note?.[0]}>
          {(f) => (
            <Input
              {...f}
              value={v.note}
              onChange={(e) => set("note", e.target.value)}
              placeholder="Opcional"
            />
          )}
        </Field>
      </div>

      {available.length === 0 ? (
        <NativeSelect disabled>
          <option>No hay categorías de este tipo</option>
        </NativeSelect>
      ) : null}

      <Button
        type="submit"
        size="lg"
        disabled={save.isPending || save.isSuccess}
        className="w-full"
      >
        {save.isPending ? <Loader2 aria-hidden className="animate-spin" /> : null}
        {save.isSuccess ? (
          <motion.span
            initial={{ scale: 0.6, opacity: 0 }}
            animate={{ scale: 1, opacity: 1 }}
            className="inline-flex items-center gap-2"
          >
            <Check aria-hidden /> Guardado
          </motion.span>
        ) : save.isPending ? (
          "Guardando…"
        ) : initial ? (
          "Guardar cambios"
        ) : kind === "INCOME" ? (
          "Guardar ingreso"
        ) : (
          "Guardar gasto"
        )}
      </Button>
    </form>
  );
}
