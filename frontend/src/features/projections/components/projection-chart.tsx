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
import { formatMoney } from "@/lib/format";

export type ChartRow = {
  year: number;
  contributed: number;
  generated: number;
  real: number;
  value: number;
};

/** Aportado vs. generado (apilado) + valor en dólares de hoy (línea punteada). */
export function ProjectionChart({ data }: { data: ChartRow[] }) {
  return (
    <>
      <ChartLegend
        items={[
          { label: "Aportado", color: "var(--chart-1)" },
          { label: "Generado", color: "var(--chart-3)" },
          { label: "Valor en USD de hoy", color: "var(--foreground)", dashed: true },
        ]}
      />
      <div
        className="mt-3 h-64 sm:h-72"
        role="img"
        aria-label="Proyección: aportado versus generado por año"
      >
        <ResponsiveContainer width="100%" height="100%">
          <AreaChart data={data} margin={{ top: 8, right: 4, left: 0, bottom: 0 }}>
            <CartesianGrid vertical={false} stroke={GRID_STROKE} />
            <XAxis
              dataKey="year"
              tick={AXIS_TICK}
              tickLine={false}
              axisLine={false}
              tickFormatter={(y: number) => `${y}a`}
              minTickGap={16}
            />
            <YAxis
              tick={AXIS_TICK}
              tickLine={false}
              axisLine={false}
              width={56}
              tickFormatter={(v: number) =>
                formatMoney(v, "USD", { compact: true, decimals: 0 }).replace("US$ ", "")
              }
            />
            <Tooltip
              cursor={{ stroke: "var(--muted-foreground)", strokeDasharray: "3 3" }}
              content={({ active, payload }) => {
                const p = payload?.[0]?.payload as ChartRow | undefined;
                if (!active || !p) return null;
                return (
                  <ChartTooltipBox
                    title={`Año ${p.year}`}
                    rows={[
                      {
                        label: "Valor",
                        value: formatMoney(p.value, "USD", { decimals: 0 }),
                        emphasis: true,
                      },
                      {
                        label: "Aportado",
                        value: formatMoney(p.contributed, "USD", { decimals: 0 }),
                        color: "var(--chart-1)",
                      },
                      {
                        label: "Generado",
                        value: formatMoney(p.generated, "USD", { decimals: 0, signed: true }),
                        color: "var(--chart-3)",
                      },
                      {
                        label: "En USD de hoy",
                        value: formatMoney(p.real, "USD", { decimals: 0 }),
                        color: "var(--foreground)",
                        dashed: true,
                      },
                    ]}
                  />
                );
              }}
            />
            <Area
              type="monotone"
              dataKey="contributed"
              stackId="v"
              stroke="var(--chart-1)"
              strokeWidth={2}
              fill="var(--chart-1)"
              fillOpacity={0.22}
              isAnimationActive={false}
            />
            <Area
              type="monotone"
              dataKey="generated"
              stackId="v"
              stroke="var(--chart-3)"
              strokeWidth={2}
              fill="var(--chart-3)"
              fillOpacity={0.22}
              isAnimationActive={false}
            />
            <Line
              type="monotone"
              dataKey="real"
              stroke="var(--foreground)"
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
  );
}
