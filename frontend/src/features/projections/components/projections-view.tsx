import { Bookmark, RotateCcw, Save, Trash2 } from "lucide-react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { Field, Segmented } from "@/components/forms/field";
import { PageHeader, Section } from "@/components/layout/section";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { ErrorState } from "@/components/feedback/states";
import { ApiError, useApiMutation } from "@/hooks/use-api-mutation";
import { useDebouncedValue } from "@/hooks/use-debounced-value";
import { formatMoney, formatNumber, formatPct } from "@/lib/format";
import { cn } from "@/lib/utils";
import { projectionInputsSchema, type ProjectionInputs } from "../schemas";
import {
  deleteScenario,
  saveScenario,
  simulateQuery,
  type CryptoScenario,
  type ProjectionStart,
} from "../api";
import { ProjectionChart } from "./projection-chart";

type Draft = Omit<
  ProjectionInputs,
  | "initialUsd"
  | "monthlyContributionUsd"
  | "growthValue"
  | "capMonthlyUsd"
  | "years"
  | "inflationPct"
  | "withdrawalRatePct"
  | "assets"
> & {
  initialUsd: string;
  monthlyContributionUsd: string;
  growthValue: string;
  capMonthlyUsd: string;
  years: string;
  inflationPct: string;
  withdrawalRatePct: string;
  assets: {
    symbol: string;
    weightPct: string;
    isCrypto: boolean;
    expectedReturnPct: string;
    scenarios?: { bear: string; base: string; bull: string };
  }[];
};

const toDraft = (i: ProjectionInputs): Draft => ({
  ...i,
  initialUsd: String(i.initialUsd),
  monthlyContributionUsd: String(i.monthlyContributionUsd),
  growthValue: String(i.growthValue),
  capMonthlyUsd: i.capMonthlyUsd === null ? "" : String(i.capMonthlyUsd),
  years: String(i.years),
  inflationPct: String(i.inflationPct),
  withdrawalRatePct: String(i.withdrawalRatePct),
  assets: i.assets.map((a) => ({
    ...a,
    weightPct: String(a.weightPct),
    expectedReturnPct: String(a.expectedReturnPct),
    scenarios: a.scenarios
      ? {
          bear: String(a.scenarios.bear),
          base: String(a.scenarios.base),
          bull: String(a.scenarios.bull),
        }
      : undefined,
  })),
});

const n = (s: string) => s.trim().replace(",", ".");

const SCENARIO_LABEL: Record<CryptoScenario, string> = {
  bear: "Bajista",
  base: "Base",
  bull: "Alcista",
};

export function ProjectionsView({ start }: { start: ProjectionStart }) {
  const [draft, setDraft] = useState<Draft>(() => toDraft(start.defaults));
  const [loadedId, setLoadedId] = useState<string | undefined>();
  const [saveOpen, setSaveOpen] = useState(false);
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => setDraft((d) => ({ ...d, [k]: v }));

  const parsed = useMemo(
    () =>
      projectionInputsSchema.safeParse({
        ...draft,
        initialUsd: n(draft.initialUsd),
        monthlyContributionUsd: n(draft.monthlyContributionUsd),
        growthValue: n(draft.growthValue),
        capMonthlyUsd: draft.capMonthlyUsd.trim() ? n(draft.capMonthlyUsd) : null,
        years: n(draft.years),
        inflationPct: n(draft.inflationPct),
        withdrawalRatePct: n(draft.withdrawalRatePct),
        assets: draft.assets.map((a) => ({
          ...a,
          weightPct: n(a.weightPct),
          expectedReturnPct: n(a.expectedReturnPct),
          scenarios: a.scenarios
            ? { bear: n(a.scenarios.bear), base: n(a.scenarios.base), bull: n(a.scenarios.bull) }
            : undefined,
        })),
      }),
    [draft],
  );

  // La proyección la calcula la API. Se espera a que se deje de tipear y, mientras llega la
  // respuesta nueva, se sigue mostrando la anterior (sin parpadeos en el gráfico).
  const inputs = useDebouncedValue(parsed.success ? parsed.data : null, 300);
  const sim = useQuery({ ...simulateQuery(inputs), placeholderData: keepPreviousData });
  const result = parsed.success ? sim.data : undefined;

  const chartData = useMemo(
    () =>
      result
        ? [
            {
              year: 0,
              contributed: Number(draft.initialUsd) || 0,
              generated: 0,
              real: Number(draft.initialUsd) || 0,
              value: Number(draft.initialUsd) || 0,
            },
            ...result.years.map((y) => ({
              year: y.year,
              contributed: y.contributed.toNumber(),
              generated: Math.max(0, y.generated.toNumber()),
              real: y.realValue.toNumber(),
              value: y.value.toNumber(),
            })),
          ]
        : [],
    [result, draft.initialUsd],
  );

  const hasCrypto = draft.assets.some((a) => a.isCrypto);
  const f = result?.final;
  const del = useApiMutation(deleteScenario, { successMessage: "Escenario eliminado" });

  return (
    <>
      <PageHeader
        title="Proyecciones"
        description="Hasta dónde puede llegar tu cartera. Estimaciones, no promesas."
        action={
          <Button variant="outline" onClick={() => setSaveOpen(true)} disabled={!parsed.success}>
            <Save aria-hidden /> <span className="hidden sm:inline">Guardar escenario</span>
            <span className="sm:hidden">Guardar</span>
          </Button>
        }
      />

      {start.scenarios.length ? (
        <div className="mb-5 flex flex-wrap items-center gap-2" aria-label="Escenarios guardados">
          {start.scenarios.map((s) => (
            <span
              key={s.id}
              className={cn(
                "inline-flex items-center rounded-full border bg-card pl-3 text-sm font-semibold",
                loadedId === s.id && "border-primary text-primary",
              )}
            >
              <button
                type="button"
                className="inline-flex items-center gap-1.5 py-1.5"
                onClick={() => {
                  setDraft(toDraft(s.inputs));
                  setLoadedId(s.id);
                }}
              >
                <Bookmark aria-hidden className="size-3.5" /> {s.name}
              </button>
              <button
                type="button"
                aria-label={`Eliminar escenario ${s.name}`}
                className="ml-1 grid size-8 place-items-center rounded-full text-muted-foreground hover:text-loss"
                onClick={() => del.mutate({ id: s.id })}
              >
                <Trash2 aria-hidden className="size-3.5" />
              </button>
            </span>
          ))}
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              setDraft(toDraft(start.defaults));
              setLoadedId(undefined);
            }}
          >
            <RotateCcw aria-hidden /> Datos reales
          </Button>
        </div>
      ) : null}

      <div className="grid gap-5 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.4fr)]">
        {/* Controles */}
        <div className="grid min-w-0 grid-cols-1 content-start gap-5">
          <Section id="parametros" title="Parámetros">
            <div className="grid grid-cols-2 gap-3">
              <Field
                label="Capital inicial (USD)"
                hint={`Tu cartera hoy: ${formatMoney(start.real.portfolioUsd, "USD", { decimals: 0 })}`}
                className="col-span-2"
              >
                {(p) => (
                  <Input
                    {...p}
                    inputMode="decimal"
                    value={draft.initialUsd}
                    onChange={(e) => set("initialUsd", e.target.value)}
                    className="num"
                  />
                )}
              </Field>
              <Field
                label="Aporte mensual (USD)"
                hint={
                  start.real.monthlyInvestUsd > 0
                    ? `Según tu reparto: ${formatMoney(start.real.monthlyInvestUsd, "USD", { decimals: 0 })}`
                    : undefined
                }
                className="col-span-2"
              >
                {(p) => (
                  <Input
                    {...p}
                    inputMode="decimal"
                    value={draft.monthlyContributionUsd}
                    onChange={(e) => set("monthlyContributionUsd", e.target.value)}
                    className="num"
                  />
                )}
              </Field>
              <div className="col-span-2 grid gap-1.5">
                <span className="text-label">Aumento anual del aporte</span>
                <Segmented
                  name="Tipo de aumento"
                  value={draft.growthMode}
                  onChange={(m) => set("growthMode", m)}
                  options={[
                    { value: "pct", label: "Porcentaje" },
                    { value: "fixed", label: "Monto fijo" },
                  ]}
                />
              </div>
              <Field
                label={draft.growthMode === "pct" ? "Aumento (% anual)" : "Suma por año (USD/mes)"}
              >
                {(p) => (
                  <Input
                    {...p}
                    inputMode="decimal"
                    value={draft.growthValue}
                    onChange={(e) => set("growthValue", e.target.value)}
                    className="num"
                  />
                )}
              </Field>
              <Field label="Tope (USD/mes)" hint="Opcional">
                {(p) => (
                  <Input
                    {...p}
                    inputMode="decimal"
                    value={draft.capMonthlyUsd}
                    placeholder="Sin tope"
                    onChange={(e) => set("capMonthlyUsd", e.target.value)}
                    className="num"
                  />
                )}
              </Field>
              <div className="col-span-2 grid gap-2">
                <label htmlFor="years" className="flex items-center justify-between text-label">
                  Años <span className="num text-base font-bold">{draft.years}</span>
                </label>
                <input
                  id="years"
                  type="range"
                  min={1}
                  max={50}
                  step={1}
                  value={Number(draft.years) || 1}
                  onChange={(e) => set("years", e.target.value)}
                  className="w-full accent-[var(--primary)]"
                />
              </div>
              <Field label="Inflación USD (% anual)">
                {(p) => (
                  <Input
                    {...p}
                    inputMode="decimal"
                    value={draft.inflationPct}
                    onChange={(e) => set("inflationPct", e.target.value)}
                    className="num"
                  />
                )}
              </Field>
              <Field label="Tasa de retiro (%)" hint="Regla del 4%">
                {(p) => (
                  <Input
                    {...p}
                    inputMode="decimal"
                    value={draft.withdrawalRatePct}
                    onChange={(e) => set("withdrawalRatePct", e.target.value)}
                    className="num"
                  />
                )}
              </Field>
            </div>
          </Section>

          <Section
            id="rendimientos"
            title="Rendimiento esperado"
            description={
              start.real.hasTargets
                ? "Ponderado por tu distribución objetivo"
                : "Ponderado por tu distribución actual"
            }
          >
            {hasCrypto ? (
              <div className="mb-4 grid gap-1.5">
                <span className="text-label">Escenario cripto</span>
                <Segmented
                  name="Escenario cripto"
                  value={draft.cryptoScenario}
                  onChange={(s) => set("cryptoScenario", s)}
                  options={(["bear", "base", "bull"] as const).map((s) => ({
                    value: s,
                    label: SCENARIO_LABEL[s],
                  }))}
                />
              </div>
            ) : null}
            <ul className="grid gap-2.5">
              {draft.assets.map((a, i) => (
                <li key={a.symbol} className="grid grid-cols-[1fr_84px_96px] items-center gap-2">
                  <span className="truncate font-semibold">
                    {a.symbol}
                    {a.isCrypto ? (
                      <span className="ml-1.5 rounded-full bg-warning-soft px-1.5 py-0.5 text-[10px] font-bold text-warning">
                        CRIPTO
                      </span>
                    ) : null}
                  </span>
                  <div className="relative">
                    <Input
                      aria-label={`Peso de ${a.symbol} (%)`}
                      inputMode="decimal"
                      value={a.weightPct}
                      onChange={(e) =>
                        setDraft((d) => ({
                          ...d,
                          assets: d.assets.map((x, j) =>
                            j === i ? { ...x, weightPct: e.target.value } : x,
                          ),
                        }))
                      }
                      className="num h-10 pr-6 text-right text-sm"
                    />
                    <span
                      aria-hidden
                      className="pointer-events-none absolute top-1/2 right-2.5 -translate-y-1/2 text-xs text-muted-foreground"
                    >
                      %
                    </span>
                  </div>
                  <div className="relative">
                    <Input
                      aria-label={`Rendimiento anual de ${a.symbol}${a.isCrypto ? ` (escenario ${SCENARIO_LABEL[draft.cryptoScenario].toLowerCase()})` : ""}`}
                      inputMode="decimal"
                      value={
                        a.isCrypto && a.scenarios
                          ? a.scenarios[draft.cryptoScenario]
                          : a.expectedReturnPct
                      }
                      onChange={(e) =>
                        setDraft((d) => ({
                          ...d,
                          assets: d.assets.map((x, j) =>
                            j !== i
                              ? x
                              : x.isCrypto && x.scenarios
                                ? {
                                    ...x,
                                    scenarios: {
                                      ...x.scenarios,
                                      [d.cryptoScenario]: e.target.value,
                                    },
                                  }
                                : { ...x, expectedReturnPct: e.target.value },
                          ),
                        }))
                      }
                      className="num h-10 pr-12 text-right text-sm"
                    />
                    <span
                      aria-hidden
                      className="pointer-events-none absolute top-1/2 right-2.5 -translate-y-1/2 text-xs text-muted-foreground"
                    >
                      %/año
                    </span>
                  </div>
                </li>
              ))}
            </ul>
            <p className="mt-3 text-xs text-muted-foreground">
              Columnas: peso en la cartera y rendimiento anual esperado en USD. Editalos para probar
              supuestos.
            </p>
          </Section>
        </div>

        {/* Resultados */}
        <div className="grid min-w-0 grid-cols-1 content-start gap-5">
          {!parsed.success ? (
            <Section>
              <p role="alert" className="text-sm font-medium text-loss">
                {parsed.error.issues[0]?.message ?? "Revisá los parámetros."}
              </p>
            </Section>
          ) : f && result ? (
            <>
              <section
                aria-label="Resultado de la proyección"
                className="relative overflow-hidden rounded-[var(--radius-card)] bg-hero p-6 text-hero-foreground shadow-[var(--shadow-hero)] sm:p-8"
              >
                <div
                  aria-hidden
                  className="pointer-events-none absolute -top-24 -right-16 size-64 rounded-full bg-white/10 blur-2xl"
                />
                <div className="relative">
                  <p className="text-sm text-hero-muted">
                    En {draft.years} años, con un rendimiento ponderado de{" "}
                    <span className="num font-semibold text-hero-foreground">
                      {formatPct(result.weightedReturnPct.toNumber(), { decimals: 1 })}
                    </span>
                  </p>
                  <p className="num mt-2 text-[2.5rem] leading-none font-bold tracking-[-0.035em] sm:text-5xl">
                    {formatMoney(f.value.toNumber(), "USD", { decimals: 0 })}
                  </p>
                  <p className="num mt-2 text-sm text-hero-muted">
                    ≈ {formatMoney(f.realValue.toNumber(), "USD", { decimals: 0 })} en dólares de
                    hoy
                  </p>
                  <dl className="mt-6 grid grid-cols-2 gap-4 border-t border-white/15 pt-5 sm:grid-cols-3">
                    <div>
                      <dt className="text-xs text-hero-muted">Aportado</dt>
                      <dd className="num mt-0.5 font-bold">
                        {formatMoney(f.contributed.toNumber(), "USD", { decimals: 0 })}
                      </dd>
                    </div>
                    <div>
                      <dt className="text-xs text-hero-muted">Generado</dt>
                      <dd className="num mt-0.5 font-bold">
                        {formatMoney(f.generated.toNumber(), "USD", { decimals: 0, signed: true })}
                      </dd>
                    </div>
                    <div className="col-span-2 sm:col-span-1">
                      <dt className="text-xs text-hero-muted">
                        Renta mensual ({formatNumber(draft.withdrawalRatePct, 0, 2)}%)
                      </dt>
                      <dd className="num mt-0.5 font-bold">
                        {formatMoney(f.monthlyIncomeReal.toNumber(), "USD", { decimals: 0 })}
                        <span className="ml-1 text-xs font-medium text-hero-muted">de hoy</span>
                      </dd>
                    </div>
                  </dl>
                </div>
              </section>

              <Section id="grafico" title="Aportado vs. generado">
                <ProjectionChart data={chartData} />
              </Section>

              <Section id="tabla" title="Año por año" bodyClassName="-mx-5 sm:-mx-6">
                <div className="max-h-[420px] overflow-auto">
                  <table className="num w-full min-w-[640px] text-sm whitespace-nowrap">
                    <caption className="sr-only">Proyección año por año en USD</caption>
                    <thead className="sticky top-0 bg-card text-xs text-muted-foreground">
                      <tr className="border-b">
                        {[
                          "Año",
                          "Aporte/mes",
                          "Aportado",
                          "Generado",
                          "Valor",
                          "USD de hoy",
                          "Renta/mes hoy",
                        ].map((h) => (
                          <th
                            key={h}
                            scope="col"
                            className="px-3 py-2.5 text-right font-semibold first:pl-5 first:text-left sm:first:pl-6"
                          >
                            {h}
                          </th>
                        ))}
                      </tr>
                    </thead>
                    <tbody>
                      {result.years.map((y) => (
                        <tr key={y.year} className="border-b last:border-0 hover:bg-muted/40">
                          <th
                            scope="row"
                            className="py-2 pr-3 pl-5 text-left font-semibold sm:pl-6"
                          >
                            {y.year}
                          </th>
                          <td className="px-3 text-right">
                            {formatMoney(y.monthlyContribution.toNumber(), "USD", { decimals: 0 })}
                          </td>
                          <td className="px-3 text-right">
                            {formatMoney(y.contributed.toNumber(), "USD", { decimals: 0 })}
                          </td>
                          <td
                            className={cn(
                              "px-3 text-right",
                              y.generated.isNegative() ? "text-loss" : "text-gain",
                            )}
                          >
                            {formatMoney(y.generated.toNumber(), "USD", {
                              decimals: 0,
                              signed: true,
                            })}
                          </td>
                          <td className="px-3 text-right font-bold">
                            {formatMoney(y.value.toNumber(), "USD", { decimals: 0 })}
                          </td>
                          <td className="px-3 text-right text-muted-foreground">
                            {formatMoney(y.realValue.toNumber(), "USD", { decimals: 0 })}
                          </td>
                          <td className="px-3 pr-5 text-right sm:pr-6">
                            {formatMoney(y.monthlyIncomeReal.toNumber(), "USD", { decimals: 0 })}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </Section>
              <p className="px-1 text-xs text-muted-foreground">
                Proyección matemática con rendimientos constantes: los mercados reales son volátiles
                y los rendimientos pasados no garantizan los futuros. No es asesoramiento
                financiero.
              </p>
            </>
          ) : sim.isError ? (
            <Section>
              <ErrorState onRetry={() => sim.refetch()} />
            </Section>
          ) : (
            <Skeleton className="h-80 rounded-[var(--radius-card)]" aria-label="Calculando" />
          )}
        </div>
      </div>

      <Dialog open={saveOpen} onOpenChange={setSaveOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Guardar escenario</DialogTitle>
            <DialogDescription>Guardá estos parámetros para compararlos después.</DialogDescription>
          </DialogHeader>
          {saveOpen && parsed.success ? (
            <SaveForm
              inputs={parsed.data}
              existing={start.scenarios.find((s) => s.id === loadedId)}
              onDone={(id) => {
                setLoadedId(id);
                setSaveOpen(false);
              }}
            />
          ) : null}
        </DialogContent>
      </Dialog>
    </>
  );
}

function SaveForm({
  inputs,
  existing,
  onDone,
}: {
  inputs: ProjectionInputs;
  existing?: { id: string; name: string };
  onDone: (id: string) => void;
}) {
  const [name, setName] = useState(existing?.name ?? "");
  const [asNew, setAsNew] = useState(!existing);
  const save = useApiMutation(saveScenario, {
    successMessage: "Escenario guardado",
    onSuccess: (d) => onDone(d.id),
  });
  const fe = save.error instanceof ApiError ? (save.error.fieldErrors ?? {}) : {};
  return (
    <form
      className="grid gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate({ id: asNew ? undefined : existing?.id, name, inputs });
      }}
    >
      <Field label="Nombre" error={fe.name?.[0]}>
        {(p) => (
          <Input
            {...p}
            autoFocus
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="Conservador 25 años"
          />
        )}
      </Field>
      {existing ? (
        <label className="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            checked={asNew}
            onChange={(e) => setAsNew(e.target.checked)}
            className="size-4 accent-[var(--primary)]"
          />
          Guardar como escenario nuevo
        </label>
      ) : null}
      <Button type="submit" disabled={save.isPending}>
        {save.isPending ? "Guardando…" : "Guardar"}
      </Button>
    </form>
  );
}
