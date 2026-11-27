import { AlertTriangle, Target } from "lucide-react";
import { Link } from "@tanstack/react-router";
import { EmptyState, Notice } from "@/components/feedback/states";
import { Section } from "@/components/layout/section";
import { Button } from "@/components/ui/button";
import { formatNumber, formatPct } from "@/lib/format";
import { cn } from "@/lib/utils";
import type { PortfolioDTO } from "../types";

/** Distribución actual vs. objetivo, con alertas de desvío. */
export function AllocationCard({ p }: { p: PortfolioDTO }) {
  const rows = p.holdings.filter(
    (h) => !h.archived && (Number(h.quantity) > 0 || Number(h.targetPct) > 0),
  );
  const hasTargets = rows.some((r) => Number(r.targetPct) > 0);
  const alerts = rows.filter((r) => r.alert);
  const threshold = Number(p.driftThresholdPts);

  return (
    <Section
      id="distribucion"
      title="Distribución"
      description={`Actual vs. objetivo · alerta si se desvía más de ${formatNumber(threshold, 0, 2)} pts`}
      action={
        <Button asChild variant="ghost" size="sm">
          <Link to="/inversiones/activos">Editar objetivo</Link>
        </Button>
      }
    >
      {!hasTargets ? (
        <EmptyState
          icon={Target}
          title="Definí tu distribución objetivo"
          description="Con un objetivo por activo te avisamos cuando la cartera se desbalancea y te sugerimos a dónde mandar cada aporte."
          action={
            <Button asChild>
              <Link to="/inversiones/activos">Definir objetivo</Link>
            </Button>
          }
          className="py-4"
        />
      ) : (
        <>
          {alerts.length > 0 ? (
            <Notice tone="warning" icon={AlertTriangle} className="mb-4">
              {alerts.map((a) => (
                <p key={a.id}>
                  {a.symbol} está {formatNumber(Math.abs(Number(a.driftPts)), 1)} pts{" "}
                  {Number(a.driftPts) > 0 ? "por encima" : "por debajo"} del objetivo.
                </p>
              ))}
            </Notice>
          ) : null}

          {/* Barra apilada con la distribución actual (cada segmento con 2px de separación) */}
          <div className="flex h-3 w-full gap-[2px] overflow-hidden rounded-full" aria-hidden>
            {rows
              .filter((r) => Number(r.currentPct) > 0)
              .map((r) => (
                <div
                  key={r.id}
                  className="h-full first:rounded-l-full last:rounded-r-full"
                  style={{ width: `${Number(r.currentPct)}%`, background: r.color }}
                />
              ))}
          </div>

          <ul className="mt-5 grid gap-4">
            {rows.map((r) => {
              const current = Number(r.currentPct);
              const target = Number(r.targetPct);
              const drift = Number(r.driftPts);
              return (
                <li key={r.id}>
                  <div className="mb-1.5 flex items-center justify-between gap-3 text-sm">
                    <span className="flex items-center gap-2 font-semibold">
                      <span
                        aria-hidden
                        className="size-2.5 rounded-full"
                        style={{ background: r.color }}
                      />
                      {r.symbol}
                    </span>
                    <span className="num text-muted-foreground">
                      <span className="font-semibold text-foreground">
                        {formatPct(current, { decimals: 1 })}
                      </span>
                      {" / "}
                      {formatPct(target, { decimals: 1 })}
                      <span
                        className={cn(
                          "ml-2 inline-flex items-center gap-0.5 font-semibold",
                          r.alert ? "text-warning" : "text-muted-foreground",
                        )}
                      >
                        {r.alert ? <AlertTriangle aria-hidden className="size-3.5" /> : null}
                        {drift > 0 ? "+" : drift < 0 ? "−" : ""}
                        {formatNumber(Math.abs(drift), 1)} pts
                      </span>
                    </span>
                  </div>
                  <div
                    className="relative h-2 rounded-full bg-muted"
                    role="img"
                    aria-label={`${r.symbol}: ${formatPct(current, { decimals: 1 })} actual, objetivo ${formatPct(target, { decimals: 1 })}`}
                  >
                    <div
                      className="h-full rounded-full transition-[width] duration-500 ease-soft"
                      style={{ width: `${Math.min(100, current)}%`, background: r.color }}
                    />
                    {target > 0 ? (
                      <span
                        aria-hidden
                        className="absolute -top-1 h-4 w-[3px] -translate-x-1/2 rounded-full bg-foreground ring-2 ring-card"
                        style={{ left: `${Math.min(100, target)}%` }}
                      />
                    ) : null}
                  </div>
                </li>
              );
            })}
          </ul>
          <p className="mt-4 flex items-center gap-1.5 text-xs text-muted-foreground">
            <span aria-hidden className="inline-block h-3 w-[3px] rounded-full bg-foreground" />{" "}
            marca el objetivo
          </p>
        </>
      )}
    </Section>
  );
}
