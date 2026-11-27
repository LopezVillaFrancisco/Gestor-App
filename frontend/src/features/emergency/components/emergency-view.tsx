import { useSuspenseQuery } from "@tanstack/react-query";
import { CheckCircle2, LifeBuoy, Plus, Trash2 } from "lucide-react";
import { Link } from "@tanstack/react-router";
import { useState } from "react";
import { EmptyState, Notice } from "@/components/feedback/states";
import { Field, Segmented } from "@/components/forms/field";
import { FormSheet } from "@/components/layout/form-sheet";
import { PageHeader, Section, Stat } from "@/components/layout/section";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { ApiError, useApiMutation } from "@/hooks/use-api-mutation";
import { todayAR } from "@/lib/dates";
import { formatDate, formatMoney, formatNumber } from "@/lib/format";
import { normalizeAmount } from "@/lib/parse";
import {
  addBalance,
  deleteBalance,
  emergencyQuery,
  saveEmergencySettings,
  type EmergencyDTO,
} from "../api";

export function EmergencyView() {
  const { data: e } = useSuspenseQuery(emergencyQuery);
  const [updating, setUpdating] = useState(false);
  const s = e.status;
  const progress = Number(s.progressPct);

  return (
    <>
      <PageHeader
        title="Colchón"
        description="Tu fondo de emergencia, medido en meses de gastos."
        action={
          <Button onClick={() => setUpdating(true)}>
            <Plus aria-hidden /> Actualizar saldo
          </Button>
        }
      />

      <div className="grid gap-5 lg:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)]">
        <div className="grid min-w-0 grid-cols-1 content-start gap-5">
          <section
            aria-label="Progreso del colchón"
            className="card-surface overflow-hidden p-6 sm:p-8"
          >
            <div className="flex items-start justify-between gap-4">
              <div>
                <p className="text-label text-muted-foreground">
                  Saldo actual · {e.settings.location}
                </p>
                <p className="num mt-1 text-[2.25rem] leading-none font-bold tracking-tight">
                  {formatMoney(s.balanceUsd, "USD")}
                </p>
                {s.balanceArs ? (
                  <p className="num mt-1.5 text-sm text-muted-foreground">
                    ≈ {formatMoney(s.balanceArs, "ARS", { decimals: 0 })}
                  </p>
                ) : null}
              </div>
              {s.complete ? (
                <span className="inline-flex items-center gap-1 rounded-full bg-gain-soft px-3 py-1 text-sm font-semibold text-gain">
                  <CheckCircle2 aria-hidden className="size-4" /> Completo
                </span>
              ) : null}
            </div>

            {s.hasBaseline ? (
              <>
                <div className="mt-6">
                  <div className="mb-2 flex items-baseline justify-between text-sm">
                    <span className="font-semibold">
                      {formatNumber(progress, 0, 0)}% del objetivo
                    </span>
                    <span className="num text-muted-foreground">
                      Objetivo {formatMoney(s.targetUsd, "USD", { decimals: 0 })}
                    </span>
                  </div>
                  <div
                    role="progressbar"
                    aria-valuemin={0}
                    aria-valuemax={100}
                    aria-valuenow={Math.round(progress)}
                    aria-label="Progreso del colchón"
                    className="relative h-4 overflow-hidden rounded-full bg-muted"
                  >
                    <div
                      className="h-full rounded-full bg-primary transition-[width] duration-700 ease-soft"
                      style={{ width: `${progress}%` }}
                    />
                    {/* Marcas por mes cubierto */}
                    {Array.from({ length: e.settings.targetMonths - 1 }).map((_, i) => (
                      <span
                        key={i}
                        aria-hidden
                        className="absolute top-0 h-full w-[2px] bg-card/70"
                        style={{ left: `${((i + 1) / e.settings.targetMonths) * 100}%` }}
                      />
                    ))}
                  </div>
                  <p className="mt-2 text-xs text-muted-foreground">
                    Cada tramo es un mes de gastos.
                  </p>
                </div>
                <dl className="mt-6 grid grid-cols-2 gap-4 border-t pt-5 sm:grid-cols-3">
                  <Stat label="Meses cubiertos">
                    <span className="num">
                      {formatNumber(s.monthsCovered, 1)} / {e.settings.targetMonths}
                    </span>
                  </Stat>
                  <Stat label="Falta">
                    <span className="num">
                      {formatMoney(s.remainingUsd, "USD", { decimals: 0 })}
                    </span>
                  </Stat>
                  <Stat
                    label="Al ritmo actual"
                    hint={
                      Number(e.monthlyContributionUsd) > 0
                        ? `${formatMoney(e.monthlyContributionUsd, "USD", { decimals: 0 })}/mes`
                        : undefined
                    }
                  >
                    {s.complete
                      ? "Listo"
                      : e.monthsToComplete === null
                        ? "—"
                        : `${e.monthsToComplete} ${e.monthsToComplete === 1 ? "mes" : "meses"}`}
                  </Stat>
                </dl>
              </>
            ) : (
              <Notice tone="info" icon={LifeBuoy} className="mt-6">
                El objetivo se calcula con tu gasto mensual promedio.{" "}
                <Link to="/presupuesto" className="underline underline-offset-2">
                  Cargá tus gastos
                </Link>{" "}
                y lo vas a ver acá.
              </Notice>
            )}
          </section>

          <Section id="historial" title="Historial de saldos">
            {e.history.length === 0 ? (
              <EmptyState
                icon={LifeBuoy}
                title="Registrá el saldo de tu colchón"
                description="Cada vez que lo mires en tu FCI o cuenta, anotá el saldo. Guardamos el historial."
                action={<Button onClick={() => setUpdating(true)}>Registrar saldo</Button>}
                className="py-4"
              />
            ) : (
              <HistoryList history={e.history} />
            )}
          </Section>
        </div>

        <div className="grid min-w-0 grid-cols-1 content-start gap-5">
          <Section id="base" title="Cómo se calcula">
            <dl className="grid gap-4">
              <Stat
                label="Gasto mensual promedio"
                hint={
                  e.avgMonths.length ? `${e.avgMonths.length} meses con datos` : "Sin datos todavía"
                }
              >
                <span className="num">{formatMoney(e.avgMonthlyExpenseUsd, "USD")}</span>
              </Stat>
              <Stat label="Meses objetivo">
                <span className="num">{e.settings.targetMonths}</span>
              </Stat>
            </dl>
          </Section>
          <SettingsForm settings={e.settings} />
        </div>
      </div>

      <FormSheet
        open={updating}
        onOpenChange={setUpdating}
        title="Actualizar saldo"
        description="El último registro es tu saldo actual."
      >
        {updating ? <BalanceForm onDone={() => setUpdating(false)} /> : null}
      </FormSheet>
    </>
  );
}

function HistoryList({ history }: { history: EmergencyDTO["history"] }) {
  const del = useApiMutation(deleteBalance, {
    successMessage: "Registro eliminado",
  });
  return (
    <ul className="-mx-2 divide-y divide-border">
      {history.map((h, i) => (
        <li key={h.id} className="flex items-center gap-3 px-2 py-2.5">
          <div className="flex-1">
            <p className="num font-semibold">
              {formatMoney(h.amount, h.currency, { decimals: h.currency === "ARS" ? 0 : 2 })}
              {i === 0 ? (
                <span className="ml-2 rounded-full bg-accent px-2 py-0.5 text-[11px] font-semibold text-accent-foreground">
                  Actual
                </span>
              ) : null}
            </p>
            <p className="text-xs text-muted-foreground">
              {formatDate(h.date)}
              {h.note ? ` · ${h.note}` : ""}
            </p>
          </div>
          {h.currency === "ARS" ? (
            <span className="num text-xs text-muted-foreground">
              {formatMoney(h.amountUsd, "USD")}
            </span>
          ) : null}
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={`Eliminar saldo del ${formatDate(h.date)}`}
            onClick={() => del.mutate({ id: h.id })}
          >
            <Trash2 aria-hidden />
          </Button>
        </li>
      ))}
    </ul>
  );
}

function BalanceForm({ onDone }: { onDone: () => void }) {
  const [v, setV] = useState({
    date: todayAR(),
    amount: "",
    currency: "ARS" as "ARS" | "USD",
    note: "",
  });
  const save = useApiMutation(addBalance, {
    successMessage: "Saldo actualizado",
    onSuccess: onDone,
  });
  const fe = save.error instanceof ApiError ? (save.error.fieldErrors ?? {}) : {};
  return (
    <form
      noValidate
      className="grid gap-4"
      onSubmit={(ev) => {
        ev.preventDefault();
        save.mutate({ ...v, amount: normalizeAmount(v.amount) });
      }}
    >
      <Field label={`Saldo (${v.currency})`} error={fe.amount?.[0]}>
        {(f) => (
          <div className="relative">
            <Input
              {...f}
              autoFocus
              inputMode="decimal"
              placeholder="0"
              value={v.amount}
              onChange={(e) => setV((s) => ({ ...s, amount: e.target.value }))}
              className="num h-14 pr-24 text-2xl font-bold"
            />
            <Segmented
              name="Moneda"
              value={v.currency}
              onChange={(c) => setV((s) => ({ ...s, currency: c }))}
              options={[
                { value: "ARS", label: "ARS" },
                { value: "USD", label: "USD" },
              ]}
              className="absolute top-1/2 right-2 w-20 -translate-y-1/2 [&_button]:h-8 [&_button]:text-xs"
            />
          </div>
        )}
      </Field>
      <div className="grid grid-cols-2 gap-3">
        <Field label="Fecha" error={fe.date?.[0]}>
          {(f) => (
            <Input
              {...f}
              type="date"
              max={todayAR()}
              value={v.date}
              onChange={(e) => setV((s) => ({ ...s, date: e.target.value }))}
            />
          )}
        </Field>
        <Field label="Nota" error={fe.note?.[0]}>
          {(f) => (
            <Input
              {...f}
              value={v.note}
              onChange={(e) => setV((s) => ({ ...s, note: e.target.value }))}
              placeholder="Opcional"
            />
          )}
        </Field>
      </div>
      <Button type="submit" size="lg" disabled={save.isPending}>
        {save.isPending ? "Guardando…" : "Guardar saldo"}
      </Button>
    </form>
  );
}

function SettingsForm({ settings }: { settings: EmergencyDTO["settings"] }) {
  const [v, setV] = useState({
    targetMonths: String(settings.targetMonths),
    location: settings.location,
    prioritize: settings.prioritize,
    priorityPct: String(Number(settings.priorityPct)),
  });
  const save = useApiMutation(saveEmergencySettings, {
    successMessage: "Configuración guardada",
  });
  const fe = save.error instanceof ApiError ? (save.error.fieldErrors ?? {}) : {};
  return (
    <Section id="config" title="Configuración">
      <form
        className="grid gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate(v);
        }}
      >
        <div className="grid grid-cols-[110px_1fr] gap-3">
          <Field label="Meses" error={fe.targetMonths?.[0]}>
            {(f) => (
              <Input
                {...f}
                inputMode="numeric"
                value={v.targetMonths}
                onChange={(e) => setV((s) => ({ ...s, targetMonths: e.target.value }))}
                className="num"
              />
            )}
          </Field>
          <Field label="Dónde está" error={fe.location?.[0]}>
            {(f) => (
              <Input
                {...f}
                value={v.location}
                onChange={(e) => setV((s) => ({ ...s, location: e.target.value }))}
              />
            )}
          </Field>
        </div>
        <div className="flex items-start justify-between gap-4 rounded-2xl bg-surface-2 p-4">
          <label htmlFor="prio" className="grid gap-0.5">
            <span className="text-sm font-semibold">Priorizar el colchón</span>
            <span className="text-xs text-muted-foreground">
              Mientras no esté completo, parte de lo que va a inversiones va al colchón.
            </span>
          </label>
          <Switch
            id="prio"
            checked={v.prioritize}
            onCheckedChange={(c) => setV((s) => ({ ...s, prioritize: c }))}
          />
        </div>
        {v.prioritize ? (
          <Field
            label="% de inversiones que se redirige"
            error={fe.priorityPct?.[0]}
            hint="100% = todo lo de inversiones va al colchón"
          >
            {(f) => (
              <Input
                {...f}
                inputMode="decimal"
                value={v.priorityPct}
                onChange={(e) => setV((s) => ({ ...s, priorityPct: e.target.value }))}
                className="num"
              />
            )}
          </Field>
        ) : null}
        <Button type="submit" variant="outline" disabled={save.isPending}>
          {save.isPending ? "Guardando…" : "Guardar"}
        </Button>
      </form>
    </Section>
  );
}
