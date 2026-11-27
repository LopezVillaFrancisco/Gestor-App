import { LifeBuoy, Pencil } from "lucide-react";
import { useState } from "react";
import { Notice } from "@/components/feedback/states";
import { Field } from "@/components/forms/field";
import { Section } from "@/components/layout/section";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { ApiError, useApiMutation } from "@/hooks/use-api-mutation";
import { formatMoney, formatNumber } from "@/lib/format";
import { cn } from "@/lib/utils";
import { saveRule } from "../api";
import type { BudgetDTO } from "../types";

const PARTS = [
  { key: "spend", label: "Gastos", color: "var(--chart-2)" },
  { key: "invest", label: "Inversiones", color: "var(--chart-1)" },
  { key: "emergency", label: "Colchón", color: "var(--chart-3)" },
] as const;

export function SplitCard({ b }: { b: BudgetDTO }) {
  const [open, setOpen] = useState(false);
  const hasIncome = Number(b.summary.income.ars) > 0;
  const pctOf = (k: (typeof PARTS)[number]["key"]) =>
    Number(b.split.effective[`${k}Pct` as "spendPct" | "investPct" | "emergencyPct"]);

  return (
    <Section
      id="reparto"
      title="Reparto del ingreso"
      description={`Regla ${formatNumber(b.rule.spendPct, 0, 1)} / ${formatNumber(b.rule.investPct, 0, 1)} / ${formatNumber(b.rule.emergencyPct, 0, 1)}`}
      action={
        <Button variant="ghost" size="sm" onClick={() => setOpen(true)}>
          <Pencil aria-hidden /> Editar
        </Button>
      }
    >
      <div className="flex h-3 w-full gap-[2px] overflow-hidden rounded-full" aria-hidden>
        {PARTS.map((p) => (
          <div
            key={p.key}
            className="h-full first:rounded-l-full last:rounded-r-full"
            style={{ width: `${pctOf(p.key)}%`, background: p.color }}
          />
        ))}
      </div>
      <ul className="mt-4 grid gap-3">
        {PARTS.map((p) => (
          <li key={p.key} className="flex items-center justify-between gap-3">
            <span className="flex items-center gap-2 text-sm font-semibold">
              <span aria-hidden className="size-2.5 rounded-full" style={{ background: p.color }} />
              {p.label}
              <span className="num text-xs font-medium text-muted-foreground">
                {formatNumber(pctOf(p.key), 0, 1)}%
              </span>
            </span>
            <span className="text-right">
              <span className="num block font-bold">
                {hasIncome ? formatMoney(b.split[p.key].ars, "ARS", { decimals: 0 }) : "—"}
              </span>
              {hasIncome ? (
                <span className="num block text-xs text-muted-foreground">
                  {formatMoney(b.split[p.key].usd, "USD")}
                </span>
              ) : null}
            </span>
          </li>
        ))}
      </ul>
      {b.split.prioritized ? (
        <Notice tone="info" icon={LifeBuoy} className="mt-4">
          Tu colchón todavía no está completo: parte de lo de inversiones va al colchón.
        </Notice>
      ) : null}
      {!hasIncome ? (
        <p className="mt-4 text-sm text-muted-foreground">
          Cargá los ingresos del mes para ver cuánto corresponde a cada parte.
        </p>
      ) : null}

      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Regla de reparto</DialogTitle>
            <DialogDescription>
              Qué porcentaje del ingreso va a cada parte. Tiene que sumar 100%.
            </DialogDescription>
          </DialogHeader>
          {open ? <RuleForm rule={b.rule} onDone={() => setOpen(false)} /> : null}
        </DialogContent>
      </Dialog>
    </Section>
  );
}

function RuleForm({ rule, onDone }: { rule: BudgetDTO["rule"]; onDone: () => void }) {
  const [v, setV] = useState({
    spendPct: String(Number(rule.spendPct)),
    investPct: String(Number(rule.investPct)),
    emergencyPct: String(Number(rule.emergencyPct)),
  });
  const total = Object.values(v).reduce((s, x) => s + (Number(x.replace(",", ".")) || 0), 0);
  const save = useApiMutation(saveRule, {
    successMessage: "Regla actualizada",
    onSuccess: onDone,
  });
  const fe = save.error instanceof ApiError ? (save.error.fieldErrors ?? {}) : {};
  const ok = Math.abs(total - 100) < 0.01;
  return (
    <form
      className="grid gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate(v);
      }}
    >
      <div className="grid grid-cols-3 gap-3">
        {PARTS.map((p) => (
          <Field key={p.key} label={p.label} error={fe[`${p.key}Pct`]?.[0]}>
            {(f) => (
              <Input
                {...f}
                inputMode="decimal"
                className="num text-center"
                value={v[`${p.key}Pct` as keyof typeof v]}
                onChange={(e) => setV((s) => ({ ...s, [`${p.key}Pct`]: e.target.value }))}
              />
            )}
          </Field>
        ))}
      </div>
      <p
        className={cn(
          "num rounded-xl px-3 py-2 text-sm font-semibold",
          ok ? "bg-gain-soft text-gain" : "bg-warning-soft text-warning",
        )}
        aria-live="polite"
      >
        Total: {formatNumber(total, 0, 2)}%
      </p>
      <Button type="submit" disabled={!ok || save.isPending}>
        {save.isPending ? "Guardando…" : "Guardar regla"}
      </Button>
    </form>
  );
}
