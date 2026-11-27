import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import {
  AXIS_TICK,
  ChartLegend,
  ChartTooltipBox,
  GRID_STROKE,
} from "@/components/charts/chart-tooltip";
import { formatMoney, formatMonth, formatPct, formatShortMonth } from "@/lib/format";
import type { BudgetDTO, CategoryDTO } from "../types";

/** Gastos por categoría: barras horizontales con etiqueta directa (sin depender solo del color). */
export function CategoryBars({
  rows,
  categories,
  currency,
}: {
  rows: BudgetDTO["summary"]["expenseByCategory"];
  categories: CategoryDTO[];
  currency: "ARS" | "USD";
}) {
  const max = Math.max(...rows.map((r) => Number(currency === "ARS" ? r.ars : r.usd)), 1);
  return (
    <ul className="grid gap-3.5">
      {rows.map((r) => {
        const c = categories.find((x) => x.id === r.categoryId);
        const value = Number(currency === "ARS" ? r.ars : r.usd);
        return (
          <li key={r.categoryId}>
            <div className="mb-1.5 flex items-baseline justify-between gap-3 text-sm">
              <span className="flex min-w-0 items-center gap-2 font-semibold">
                <span
                  aria-hidden
                  className="size-2.5 shrink-0 rounded-full"
                  style={{ background: c?.color }}
                />
                <span className="truncate">{c?.name ?? "Sin categoría"}</span>
              </span>
              <span className="num shrink-0 text-muted-foreground">
                <span className="font-semibold text-foreground">
                  {formatMoney(value, currency, { decimals: currency === "ARS" ? 0 : 2 })}
                </span>
                <span className="ml-2 text-xs">{formatPct(r.pct, { decimals: 0 })}</span>
              </span>
            </div>
            <div className="h-2 rounded-full bg-muted" aria-hidden>
              <div
                className="h-full rounded-full transition-[width] duration-500 ease-soft"
                style={{ width: `${(value / max) * 100}%`, background: c?.color }}
              />
            </div>
          </li>
        );
      })}
    </ul>
  );
}

/** Ingresos vs. gastos de los últimos 6 meses (USD al MEP de cada movimiento). */
export function TrendChart({ series }: { series: BudgetDTO["series"] }) {
  const data = series.map((s) => ({
    month: s.month,
    income: Number(s.income.usd),
    expense: Number(s.expense.usd),
    savings: Number(s.savings.usd),
  }));
  return (
    <>
      <ChartLegend
        items={[
          { label: "Ingresos", color: "var(--chart-1)" },
          { label: "Gastos", color: "var(--chart-2)" },
        ]}
      />
      <div
        className="mt-3 h-52"
        role="img"
        aria-label="Ingresos y gastos de los últimos 6 meses en dólares"
      >
        <ResponsiveContainer width="100%" height="100%">
          <BarChart
            data={data}
            margin={{ top: 8, right: 0, left: 0, bottom: 0 }}
            barGap={2}
            barCategoryGap="28%"
          >
            <CartesianGrid vertical={false} stroke={GRID_STROKE} />
            <XAxis
              dataKey="month"
              tick={AXIS_TICK}
              tickLine={false}
              axisLine={false}
              tickFormatter={formatShortMonth}
            />
            <YAxis
              tick={AXIS_TICK}
              tickLine={false}
              axisLine={false}
              width={48}
              tickFormatter={(v: number) =>
                formatMoney(v, "USD", { compact: true, decimals: 0 }).replace("US$ ", "")
              }
            />
            <Tooltip
              cursor={{ fill: "var(--muted)", opacity: 0.6 }}
              content={({ active, payload }) => {
                const p = payload?.[0]?.payload as (typeof data)[number] | undefined;
                if (!active || !p) return null;
                return (
                  <ChartTooltipBox
                    title={formatMonth(p.month)}
                    rows={[
                      {
                        label: "Ingresos",
                        value: formatMoney(p.income, "USD"),
                        color: "var(--chart-1)",
                      },
                      {
                        label: "Gastos",
                        value: formatMoney(p.expense, "USD"),
                        color: "var(--chart-2)",
                      },
                      {
                        label: "Ahorro",
                        value: formatMoney(p.savings, "USD", { signed: true }),
                        emphasis: true,
                      },
                    ]}
                  />
                );
              }}
            />
            <Bar
              dataKey="income"
              fill="var(--chart-1)"
              radius={[4, 4, 0, 0]}
              maxBarSize={22}
              isAnimationActive={false}
            />
            <Bar
              dataKey="expense"
              fill="var(--chart-2)"
              radius={[4, 4, 0, 0]}
              maxBarSize={22}
              isAnimationActive={false}
            />
          </BarChart>
        </ResponsiveContainer>
      </div>
    </>
  );
}
