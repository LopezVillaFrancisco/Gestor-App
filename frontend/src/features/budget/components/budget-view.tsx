import { keepPreviousData, useQuery } from "@tanstack/react-query";
import {
  ChevronLeft,
  ChevronRight,
  Plus,
  Tags,
  TrendingDown,
  TrendingUp,
  Wallet,
} from "lucide-react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useState } from "react";
import { EmptyState, ErrorState } from "@/components/feedback/states";
import { Segmented } from "@/components/forms/field";
import { FormSheet } from "@/components/layout/form-sheet";
import { PageHeader, Section } from "@/components/layout/section";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { addMonths } from "@/lib/dates";
import { formatMoney, formatMonth, formatPct } from "@/lib/format";
import { cn } from "@/lib/utils";
import { budgetQuery } from "../api";
import { CategoryBars, TrendChart } from "./budget-charts";
import { EntriesList } from "./entries-list";
import { EntryForm } from "./entry-form";
import { AverageCard } from "./average-card";
import { SplitCard } from "./split-card";

function SummaryTile({
  label,
  ars,
  usd,
  icon: Icon,
  tone,
  extra,
}: {
  label: string;
  ars: string;
  usd: string;
  icon: typeof Wallet;
  tone: "income" | "expense" | "savings";
  extra?: React.ReactNode;
}) {
  const n = Number(ars);
  return (
    <div className="card-surface p-4 sm:p-5">
      <div className="flex items-center justify-between">
        <p className="text-label text-muted-foreground">{label}</p>
        <span
          aria-hidden
          className={cn(
            "grid size-8 place-items-center rounded-xl",
            tone === "income"
              ? "bg-gain-soft text-gain"
              : tone === "expense"
                ? "bg-loss-soft text-loss"
                : "bg-accent text-accent-foreground",
          )}
        >
          <Icon className="size-4" />
        </span>
      </div>
      <p
        className={cn(
          "num mt-2 truncate text-xl font-bold tracking-tight sm:text-2xl",
          tone === "savings" && n < 0 && "text-loss",
        )}
      >
        {formatMoney(ars, "ARS", { decimals: 0, signed: tone === "savings" })}
      </p>
      <p className="num mt-0.5 text-xs text-muted-foreground">
        {formatMoney(usd, "USD", { signed: tone === "savings" })}
        {extra}
      </p>
    </div>
  );
}

/** El mes vive en la URL (?mes=AAAA-MM): se puede compartir, recargar y volver atrás. */
export function BudgetView({ month: monthParam }: { month?: string }) {
  const navigate = useNavigate();
  const [adding, setAdding] = useState(false);
  const [catCurrency, setCatCurrency] = useState<"ARS" | "USD">("ARS");

  // keepPreviousData: al cambiar de mes se sigue viendo el anterior hasta que llega el nuevo.
  const q = useQuery({ ...budgetQuery(monthParam), placeholderData: keepPreviousData });
  const b = q.data;
  const month = monthParam ?? b?.month ?? "";

  const go = (delta: number) =>
    void navigate({ to: "/presupuesto", search: { mes: addMonths(month, delta) }, replace: true });

  const isCurrent = !b || month === b.currentMonth;

  return (
    <>
      <PageHeader
        title="Presupuesto"
        description="Ingresos, gastos y cuánto te queda para invertir."
        action={
          <Button onClick={() => setAdding(true)}>
            <Plus aria-hidden /> <span className="hidden sm:inline">Nuevo movimiento</span>
            <span className="sm:hidden">Movimiento</span>
          </Button>
        }
      />

      <div className="mb-5 flex items-center justify-between gap-3">
        <div className="flex items-center gap-1 rounded-2xl border bg-card p-1 shadow-[var(--shadow-card)]">
          <Button variant="ghost" size="icon" aria-label="Mes anterior" onClick={() => go(-1)}>
            <ChevronLeft aria-hidden />
          </Button>
          <p className="min-w-36 text-center text-sm font-bold" aria-live="polite">
            {formatMonth(month)}
          </p>
          <Button
            variant="ghost"
            size="icon"
            aria-label="Mes siguiente"
            onClick={() => go(1)}
            disabled={isCurrent}
          >
            <ChevronRight aria-hidden />
          </Button>
        </div>
        <Button asChild variant="ghost" size="sm">
          <Link to="/presupuesto/categorias">
            <Tags aria-hidden /> Categorías
          </Link>
        </Button>
      </div>

      {q.isError ? (
        <Section>
          <ErrorState onRetry={() => q.refetch()} />
        </Section>
      ) : !b ? (
        <div className="grid gap-4 sm:grid-cols-3">
          {Array.from({ length: 3 }).map((_, i) => (
            <Skeleton key={i} className="h-28 rounded-[var(--radius-card)]" />
          ))}
        </div>
      ) : (
        <div className={cn("grid gap-5 transition-opacity", q.isPlaceholderData && "opacity-60")}>
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 sm:gap-4">
            <SummaryTile
              label="Ingresos"
              ars={b.summary.income.ars}
              usd={b.summary.income.usd}
              icon={TrendingUp}
              tone="income"
            />
            <SummaryTile
              label="Gastos"
              ars={b.summary.expense.ars}
              usd={b.summary.expense.usd}
              icon={TrendingDown}
              tone="expense"
            />
            <div className="col-span-2 sm:col-span-1">
              <SummaryTile
                label="Ahorro"
                ars={b.summary.savings.ars}
                usd={b.summary.savings.usd}
                icon={Wallet}
                tone="savings"
                extra={
                  Number(b.summary.income.ars) > 0
                    ? ` · ${formatPct(b.summary.savingsRate, { decimals: 0 })} del ingreso`
                    : null
                }
              />
            </div>
          </div>

          <div className="grid gap-5 lg:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)]">
            <div className="grid min-w-0 grid-cols-1 content-start gap-5">
              <Section
                id="categorias"
                title="Gastos por categoría"
                action={
                  <Segmented
                    name="Moneda"
                    value={catCurrency}
                    onChange={setCatCurrency}
                    options={[
                      { value: "ARS", label: "ARS" },
                      { value: "USD", label: "USD" },
                    ]}
                    className="w-28"
                  />
                }
              >
                {b.summary.expenseByCategory.length ? (
                  <CategoryBars
                    rows={b.summary.expenseByCategory}
                    categories={b.categories}
                    currency={catCurrency}
                  />
                ) : (
                  <EmptyState
                    icon={TrendingDown}
                    title="Sin gastos este mes"
                    description="Cuando cargues gastos vas a ver en qué se va la plata."
                    className="py-4"
                  />
                )}
              </Section>
              <Section id="movimientos" title="Movimientos">
                <EntriesList
                  entries={b.entries}
                  categories={b.categories}
                  onAdd={() => setAdding(true)}
                />
              </Section>
            </div>
            <div className="grid min-w-0 grid-cols-1 content-start gap-5">
              <SplitCard b={b} />
              <AverageCard b={b} />
              <Section
                id="tendencia"
                title="Últimos 6 meses"
                description="En USD, al MEP de cada movimiento"
              >
                <TrendChart series={b.series} />
              </Section>
            </div>
          </div>
        </div>
      )}

      <FormSheet open={adding} onOpenChange={setAdding} title="Nuevo movimiento">
        {adding && b ? (
          <EntryForm
            categories={b.categories}
            defaultDate={isCurrent ? undefined : `${month}-01`}
            onDone={() => setAdding(false)}
          />
        ) : null}
      </FormSheet>
    </>
  );
}
