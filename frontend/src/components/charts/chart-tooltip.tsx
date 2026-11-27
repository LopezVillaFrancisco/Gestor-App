import { cn } from "@/lib/utils";

export type TooltipRow = {
  label: string;
  value: string;
  color?: string;
  dashed?: boolean;
  emphasis?: boolean;
};

/** Tooltip común a todos los gráficos: título + filas (marca de color, etiqueta, valor tabular). */
export function ChartTooltipBox({
  title,
  rows,
  className,
}: {
  title: string;
  rows: TooltipRow[];
  className?: string;
}) {
  return (
    <div
      className={cn(
        "min-w-44 rounded-2xl border bg-popover px-3.5 py-2.5 text-popover-foreground shadow-[var(--shadow-raised)]",
        className,
      )}
    >
      <p className="mb-1.5 text-xs font-semibold text-muted-foreground">{title}</p>
      <ul className="grid gap-1">
        {rows.map((r) => (
          <li key={r.label} className="flex items-center justify-between gap-4 text-sm">
            <span className="flex items-center gap-2 text-muted-foreground">
              {r.color ? (
                <span
                  aria-hidden
                  className={cn("inline-block h-0.5 w-3 rounded-full", !r.dashed && "h-2.5 w-2.5")}
                  style={
                    r.dashed
                      ? {
                          backgroundImage: `linear-gradient(90deg, ${r.color} 60%, transparent 60%)`,
                          backgroundSize: "4px 2px",
                        }
                      : { background: r.color }
                  }
                />
              ) : null}
              {r.label}
            </span>
            <span className={cn("num font-semibold text-foreground", r.emphasis && "font-bold")}>
              {r.value}
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}

/** Leyenda compacta (siempre presente con ≥ 2 series). */
export function ChartLegend({
  items,
}: {
  items: { label: string; color: string; dashed?: boolean }[];
}) {
  return (
    <ul className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs font-medium text-muted-foreground">
      {items.map((i) => (
        <li key={i.label} className="flex items-center gap-1.5">
          <span
            aria-hidden
            className="inline-block h-[3px] w-4 rounded-full"
            style={
              i.dashed
                ? {
                    backgroundImage: `linear-gradient(90deg, ${i.color} 55%, transparent 55%)`,
                    backgroundSize: "6px 3px",
                  }
                : { background: i.color }
            }
          />
          {i.label}
        </li>
      ))}
    </ul>
  );
}

export const AXIS_TICK = { fill: "var(--muted-foreground)", fontSize: 11 } as const;
export const GRID_STROKE = "var(--border)";
