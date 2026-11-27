import { LineChart as LineIcon } from "lucide-react";
import { useMemo, useState } from "react";
import {
  Area,
  AreaChart,
  CartesianGrid,
  Line,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import {
  AXIS_TICK,
  ChartLegend,
  ChartTooltipBox,
  GRID_STROKE,
} from "@/components/charts/chart-tooltip";
import { EmptyState } from "@/components/feedback/states";
import { Segmented } from "@/components/forms/field";
import { Section } from "@/components/layout/section";
import { addDays, todayAR } from "@/lib/dates";
import { formatDate, formatDayMonth, formatMoney } from "@/lib/format";
import type { PortfolioDTO } from "../types";

const RANGES = [
  { value: "1M", label: "1M", days: 31 },
  { value: "3M", label: "3M", days: 92 },
  { value: "1A", label: "1A", days: 366 },
  { value: "ALL", label: "Todo", days: 100_000 },
] as const;
type Range = (typeof RANGES)[number]["value"];

export function EvolutionChart({ history }: { history: PortfolioDTO["history"] }) {
  const [range, setRange] = useState<Range>("3M");
  const data = useMemo(() => {
    const days = RANGES.find((r) => r.value === range)!.days;
    const from = addDays(todayAR(), -days);
    return history
      .filter((h) => h.date >= from)
      .map((h) => ({ date: h.date, value: Number(h.valueUsd), invested: Number(h.investedUsd) }));
  }, [history, range]);

  return (
    <Section
      id="evolucion"
      title="Evolución"
      description="Valor de la cartera vs. lo aportado (USD)"
      action={
        history.length > 1 ? (
          <Segmented<Range>
            name="Rango"
            value={range}
            onChange={setRange}
            options={RANGES.map((r) => ({ value: r.value, label: r.label }))}
          />
        ) : null
      }
    >
      {history.length < 2 ? (
        <EmptyState
          icon={LineIcon}
          title="El gráfico se arma solo"
          description="Todos los días a la noche guardamos una foto de tu cartera. En un par de días vas a ver la curva acá."
          className="py-6"
        />
      ) : (
        <>
          <ChartLegend
            items={[
              { label: "Valor", color: "var(--chart-1)" },
              { label: "Aportado", color: "var(--muted-foreground)", dashed: true },
            ]}
          />
          <div
            className="mt-3 h-56 sm:h-64"
            role="img"
            aria-label={`Evolución del valor de la cartera, ${data.length} días`}
          >
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={data} margin={{ top: 8, right: 4, left: 0, bottom: 0 }}>
                <defs>
                  <linearGradient id="evo-fill" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="0%" stopColor="var(--chart-1)" stopOpacity={0.28} />
                    <stop offset="100%" stopColor="var(--chart-1)" stopOpacity={0} />
                  </linearGradient>
                </defs>
                <CartesianGrid vertical={false} stroke={GRID_STROKE} strokeDasharray="0" />
                <XAxis
                  dataKey="date"
                  tick={AXIS_TICK}
                  tickLine={false}
                  axisLine={false}
                  minTickGap={32}
                  tickFormatter={(d: string) => formatDayMonth(d)}
                />
                <YAxis
                  tick={AXIS_TICK}
                  tickLine={false}
                  axisLine={false}
                  width={56}
                  domain={["auto", "auto"]}
                  tickFormatter={(v: number) =>
                    formatMoney(v, "USD", { compact: true, decimals: 0 }).replace("US$ ", "")
                  }
                />
                <Tooltip
                  cursor={{
                    stroke: "var(--muted-foreground)",
                    strokeWidth: 1,
                    strokeDasharray: "3 3",
                  }}
                  content={({ active, payload }) => {
                    const p = payload?.[0]?.payload as
                      { date: string; value: number; invested: number } | undefined;
                    if (!active || !p) return null;
                    return (
                      <ChartTooltipBox
                        title={formatDate(p.date)}
                        rows={[
                          {
                            label: "Valor",
                            value: formatMoney(p.value, "USD"),
                            color: "var(--chart-1)",
                            emphasis: true,
                          },
                          {
                            label: "Aportado",
                            value: formatMoney(p.invested, "USD"),
                            color: "var(--muted-foreground)",
                            dashed: true,
                          },
                          {
                            label: "Resultado",
                            value: formatMoney(p.value - p.invested, "USD", { signed: true }),
                          },
                        ]}
                      />
                    );
                  }}
                />
                <Area
                  type="monotone"
                  dataKey="value"
                  stroke="var(--chart-1)"
                  strokeWidth={2}
                  fill="url(#evo-fill)"
                  activeDot={{ r: 5, strokeWidth: 2, stroke: "var(--card)" }}
                  isAnimationActive={false}
                />
                <Line
                  type="stepAfter"
                  dataKey="invested"
                  stroke="var(--muted-foreground)"
                  strokeWidth={1.5}
                  strokeDasharray="5 4"
                  dot={false}
                  activeDot={false}
                  isAnimationActive={false}
                />
              </AreaChart>
            </ResponsiveContainer>
          </div>
        </>
      )}
    </Section>
  );
}
