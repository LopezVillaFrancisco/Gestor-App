import { useSuspenseQuery } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowRight,
  CheckCircle2,
  LifeBuoy,
  TrendingDown,
  TrendingUp,
  Wallet,
} from "lucide-react";
import { Link } from "@tanstack/react-router";
import { EmptyState, Notice } from "@/components/feedback/states";
import { PageHeader, Section } from "@/components/layout/section";
import { Button } from "@/components/ui/button";
import { HoldingsList } from "@/features/investments/components/holdings-list";
import { PortfolioHero } from "@/features/investments/components/portfolio-hero";
import { usePortfolio } from "@/features/investments/hooks";
import { formatMoney, formatMonth, formatNumber, formatPct } from "@/lib/format";
import { cn } from "@/lib/utils";
import { homeQuery, type HomeData } from "./api";

function greeting() {
  const h = Number(
    new Intl.DateTimeFormat("es-AR", {
      hour: "numeric",
      hourCycle: "h23",
      timeZone: "America/Argentina/Buenos_Aires",
    }).format(new Date()),
  );
  return h < 13 ? "Buen día" : h < 20 ? "Buenas tardes" : "Buenas noches";
}

function MonthCard({ m }: { m: HomeData["month"] }) {
  const s = m.summary;
  const hasData = Number(s.income.ars) > 0 || Number(s.expense.ars) > 0;
  return (
    <Section
      title={formatMonth(m.month)}
      action={
        <Button asChild variant="ghost" size="sm">
          <Link to="/presupuesto">
            Presupuesto <ArrowRight aria-hidden />
          </Link>
        </Button>
      }
    >
      {hasData ? (
        <>
          <dl className="grid grid-cols-3 gap-3">
            {[
              { label: "Ingresos", v: s.income.ars, icon: TrendingUp, tone: "text-gain" },
              { label: "Gastos", v: s.expense.ars, icon: TrendingDown, tone: "text-loss" },
              { label: "Ahorro", v: s.savings.ars, icon: Wallet, tone: "text-primary" },
            ].map((x) => (
              <div key={x.label} className="min-w-0">
                <dt className="flex items-center gap-1 text-xs text-muted-foreground">
                  <x.icon aria-hidden className={cn("size-3.5", x.tone)} /> {x.label}
                </dt>
                <dd className="num mt-1 truncate font-bold">
                  {formatMoney(x.v, "ARS", { decimals: 0, compact: Math.abs(Number(x.v)) >= 1e6 })}
                </dd>
              </div>
            ))}
          </dl>
          {Number(s.income.ars) > 0 ? (
            <p className="num mt-4 rounded-2xl bg-surface-2 px-4 py-3 text-sm">
              Este mes te corresponde invertir{" "}
              <span className="font-bold">
                {formatMoney(m.split.invest.ars, "ARS", { decimals: 0 })}
              </span>{" "}
              <span className="text-muted-foreground">
                ({formatMoney(m.split.invest.usd, "USD")})
              </span>
              {Number(m.split.emergency.ars) > 0 ? (
                <>
                  {" "}
                  y guardar{" "}
                  <span className="font-bold">
                    {formatMoney(m.split.emergency.ars, "ARS", { decimals: 0 })}
                  </span>{" "}
                  en el colchón.
                </>
              ) : (
                "."
              )}{" "}
              <span className="text-muted-foreground">
                Ahorro: {formatPct(s.savingsRate, { decimals: 0 })} del ingreso.
              </span>
            </p>
          ) : null}
        </>
      ) : (
        <EmptyState
          icon={Wallet}
          title="Empezá a medir tus gastos"
          description="Cargá ingresos y gastos del mes: con eso calculamos cuánto invertir y tu colchón."
          action={
            <Button asChild>
              <Link to="/presupuesto">Cargar movimiento</Link>
            </Button>
          }
          className="py-4"
        />
      )}
    </Section>
  );
}

function EmergencyCard({ e }: { e: HomeData["emergency"] }) {
  const pct = Number(e.progressPct);
  return (
    <Link
      to="/colchon"
      className="card-surface group block p-5 transition-shadow hover:shadow-[var(--shadow-raised)] sm:p-6"
    >
      <div className="flex items-center justify-between">
        <p className="flex items-center gap-2 font-bold">
          <LifeBuoy aria-hidden className="size-4 text-primary" /> Colchón
        </p>
        {e.complete ? (
          <span className="inline-flex items-center gap-1 text-sm font-semibold text-gain">
            <CheckCircle2 aria-hidden className="size-4" /> Completo
          </span>
        ) : (
          <ArrowRight
            aria-hidden
            className="size-4 text-muted-foreground transition-transform group-hover:translate-x-0.5"
          />
        )}
      </div>
      {e.hasBaseline ? (
        <>
          <p className="num mt-3 text-sm text-muted-foreground">
            <span className="text-lg font-bold text-foreground">
              {formatMoney(e.balanceUsd, "USD", { decimals: 0 })}
            </span>{" "}
            de {formatMoney(e.targetUsd, "USD", { decimals: 0 })}
          </p>
          <div
            className="mt-3 h-2.5 overflow-hidden rounded-full bg-muted"
            role="progressbar"
            aria-valuenow={Math.round(pct)}
            aria-valuemin={0}
            aria-valuemax={100}
            aria-label="Progreso del colchón"
          >
            <div
              className="h-full rounded-full bg-primary transition-[width] duration-700 ease-soft"
              style={{ width: `${pct}%` }}
            />
          </div>
          <p className="num mt-2 text-xs text-muted-foreground">
            {formatNumber(e.monthsCovered, 1)} de {e.targetMonths} meses de gastos cubiertos
          </p>
        </>
      ) : (
        <p className="mt-3 text-sm text-muted-foreground">
          Se calcula con tu gasto promedio. Cargá gastos para ver el objetivo.
        </p>
      )}
    </Link>
  );
}

export function HomeView() {
  const { data } = useSuspenseQuery(homeQuery);
  const { data: p } = usePortfolio();
  const open = p.holdings.filter((h) => Number(h.quantity) > 0);

  return (
    <>
      <PageHeader title={greeting()} description="Así están tus finanzas hoy." />
      <div className="grid gap-5 lg:grid-cols-[minmax(0,1.35fr)_minmax(0,1fr)]">
        <div className="grid min-w-0 grid-cols-1 content-start gap-5">
          {open.length ? (
            <PortfolioHero p={p} />
          ) : (
            <Section>
              <EmptyState
                icon={Wallet}
                title="Armá tu cartera"
                description="Agregá tus activos y cargá tu primera operación para ver el valor en vivo."
                action={
                  <Button asChild>
                    <Link to="/inversiones">Ir a Inversiones</Link>
                  </Button>
                }
              />
            </Section>
          )}
          {p.alerts > 0 ? (
            <Notice tone="warning" icon={AlertTriangle}>
              {p.alerts === 1 ? "Un activo se desvió" : `${p.alerts} activos se desviaron`} del
              objetivo.{" "}
              <Link to="/inversiones" hash="distribucion" className="underline underline-offset-2">
                Ver distribución
              </Link>
            </Notice>
          ) : null}
          <MonthCard m={data.month} />
        </div>
        <div className="grid min-w-0 grid-cols-1 content-start gap-5">
          <EmergencyCard e={data.emergency} />
          {open.length ? (
            <Section
              title="Posiciones"
              action={
                <Button asChild variant="ghost" size="sm">
                  <Link to="/inversiones">
                    Ver todo <ArrowRight aria-hidden />
                  </Link>
                </Button>
              }
            >
              <HoldingsList holdings={open.slice(0, 5)} />
            </Section>
          ) : null}
        </div>
      </div>
    </>
  );
}
