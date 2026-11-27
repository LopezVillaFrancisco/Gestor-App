import { Clock, ListOrdered, Settings2, Wallet } from "lucide-react";
import { Link } from "@tanstack/react-router";
import { EmptyState, Notice } from "@/components/feedback/states";
import { PageHeader, Section } from "@/components/layout/section";
import { Button } from "@/components/ui/button";
import { usePortfolio } from "../hooks";
import type { AssetDTO } from "../types";
import { AllocationCard } from "./allocation-card";
import { ContributionPlanner } from "./contribution-planner";
import { EvolutionChart } from "./evolution-chart";
import { HoldingsList } from "./holdings-list";
import { NewOperationButton } from "./new-operation-button";
import { PortfolioHero } from "./portfolio-hero";

export function InvestmentsView({ assets, brokers }: { assets: AssetDTO[]; brokers: string[] }) {
  const { data: p } = usePortfolio();
  const open = p.holdings.filter((h) => Number(h.quantity) > 0);
  const closed = p.holdings.filter((h) => Number(h.quantity) === 0 && h.operationsCount > 0);

  return (
    <>
      <PageHeader
        title="Inversiones"
        description="Tu cartera en dólares, con precios en vivo."
        action={<NewOperationButton assets={assets} brokers={brokers} />}
      />

      {open.length === 0 ? (
        <Section>
          <EmptyState
            icon={Wallet}
            title={assets.length ? "Cargá tu primera operación" : "Empezá agregando tus activos"}
            description={
              assets.length
                ? "Registrá una compra (fecha, cantidad, precio y dólar del día) y armamos tu cartera con precios reales."
                : "Sumá los activos que tenés (ej. SPY, QQQ, MCD, IBIT como CEDEARs) y tu distribución objetivo."
            }
            action={
              <NewOperationButton assets={assets} brokers={brokers} label="Cargar operación" />
            }
          />
        </Section>
      ) : (
        <div className="grid gap-5 lg:grid-cols-[minmax(0,1.35fr)_minmax(0,1fr)]">
          <div className="grid min-w-0 grid-cols-1 gap-5">
            <PortfolioHero p={p} />
            {p.hasStaleQuotes || p.fx.error ? (
              <Notice tone="warning" icon={Clock}>
                Algunos precios no se pudieron actualizar: mostramos el último guardado con su
                fecha.
              </Notice>
            ) : null}
            <EvolutionChart history={p.history} />
            <Section
              id="posiciones"
              title="Posiciones"
              action={
                <Button asChild variant="ghost" size="sm">
                  <Link to="/inversiones/operaciones">
                    <ListOrdered aria-hidden /> Operaciones
                  </Link>
                </Button>
              }
            >
              <HoldingsList holdings={open} />
              {closed.length > 0 ? (
                <details className="mt-3">
                  <summary className="cursor-pointer text-sm font-semibold text-muted-foreground">
                    Posiciones cerradas ({closed.length})
                  </summary>
                  <div className="mt-2">
                    <HoldingsList holdings={closed} />
                  </div>
                </details>
              ) : null}
            </Section>
          </div>
          <div className="grid min-w-0 grid-cols-1 content-start gap-5">
            <AllocationCard p={p} />
            <ContributionPlanner p={p} />
            <Button asChild variant="outline" className="justify-self-start">
              <Link to="/inversiones/activos">
                <Settings2 aria-hidden /> Activos, objetivos y ratios
              </Link>
            </Button>
          </div>
        </div>
      )}
    </>
  );
}
