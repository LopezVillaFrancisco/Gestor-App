import { Clock } from "lucide-react";
import { Delta } from "@/components/finance/delta";
import { Money } from "@/components/finance/money";
import { formatMoney, formatPct, formatRelative } from "@/lib/format";
import type { PortfolioDTO } from "../types";

/** Card principal: valor total, variación del día y ganancia total. */
export function PortfolioHero({ p }: { p: PortfolioDTO }) {
  const t = p.totals;
  return (
    <section
      aria-label="Resumen de la cartera"
      className="relative animate-in overflow-hidden rounded-[var(--radius-card)] bg-hero p-6 text-hero-foreground shadow-[var(--shadow-hero)] duration-500 ease-soft fade-in slide-in-from-bottom-2 sm:p-8"
    >
      {/* Brillos decorativos */}
      <div
        aria-hidden
        className="pointer-events-none absolute -top-24 -right-16 size-64 rounded-full bg-white/10 blur-2xl"
      />
      <div
        aria-hidden
        className="pointer-events-none absolute -bottom-28 -left-10 size-56 rounded-full bg-fuchsia-400/20 blur-3xl"
      />

      <div className="relative">
        <div className="flex items-center justify-between gap-3">
          <p className="text-sm font-medium text-hero-muted">Valor de la cartera</p>
          {p.fx.mep ? (
            <span className="num rounded-full bg-white/15 px-2.5 py-1 text-xs font-semibold">
              MEP {formatMoney(p.fx.mep, "ARS", { decimals: 0 })}
            </span>
          ) : null}
        </div>
        <p className="mt-2 text-[2.5rem] leading-none font-bold tracking-[-0.035em] sm:text-5xl">
          <Money value={t.valueUsd} currency="USD" />
        </p>
        {t.valueArs ? (
          <p className="mt-2 text-sm text-hero-muted">
            ≈ <Money value={t.valueArs} currency="ARS" decimals={0} />
          </p>
        ) : null}

        <div className="mt-4 flex flex-wrap items-center gap-2 text-sm">
          <Delta value={t.dayChangeUsd} kind="money" variant="onHero" />
          <Delta value={t.dayChangePct} variant="onHero" />
          <span className="text-hero-muted">hoy</span>
        </div>

        <dl className="mt-6 grid grid-cols-2 gap-x-4 gap-y-4 border-t border-white/15 pt-5 xl:grid-cols-4">
          <div>
            <dt className="text-xs text-hero-muted">Aportado neto</dt>
            <dd className="mt-0.5 font-bold">
              <Money value={t.netContributedUsd} currency="USD" />
            </dd>
          </div>
          <div>
            <dt className="text-xs text-hero-muted">Ganancia total</dt>
            <dd className="mt-0.5 font-bold">
              <Money value={t.totalGainUsd} currency="USD" signed />
              <span className="num block text-xs font-semibold text-hero-muted">
                {formatPct(t.totalGainPct, { signed: true })}
              </span>
            </dd>
          </div>
          <div>
            <dt className="text-xs text-hero-muted">No realizada</dt>
            <dd className="mt-0.5 font-bold">
              <Money value={t.unrealizedUsd} currency="USD" signed />
            </dd>
          </div>
          <div>
            <dt className="text-xs text-hero-muted">Realizada</dt>
            <dd className="mt-0.5 font-bold">
              <Money value={t.realizedUsd} currency="USD" signed />
            </dd>
          </div>
        </dl>

        {p.fx.fetchedAt ? (
          <p className="mt-4 flex items-center gap-1.5 text-xs text-hero-muted">
            <Clock aria-hidden className="size-3.5" /> Precios y dólar actualizados{" "}
            {formatRelative(p.generatedAt)}
          </p>
        ) : null}
      </div>
    </section>
  );
}
