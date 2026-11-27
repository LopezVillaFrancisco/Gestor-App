import { useSuspenseQuery } from "@tanstack/react-query";
import { getRouteApi } from "@tanstack/react-router";
import { PageHeader, Section } from "@/components/layout/section";
import { assetsQuery, brokersQuery, portfolioQuery } from "@/features/investments/api";
import { AssetDetail } from "@/features/investments/components/asset-detail";
import { AssetsManager } from "@/features/investments/components/assets-manager";
import { InvestmentsView } from "@/features/investments/components/investments-view";
import { NewOperationButton } from "@/features/investments/components/new-operation-button";
import { OperationsList } from "@/features/investments/components/operations-list";
import { settingsQuery } from "@/features/settings/api";
import { BackLink } from "./back-link";
import { NotFound } from "./states";

export function InvestmentsPage() {
  const { data: assets } = useSuspenseQuery(assetsQuery);
  const { data: brokers } = useSuspenseQuery(brokersQuery);
  return <InvestmentsView assets={assets} brokers={brokers} />;
}

const assetRoute = getRouteApi("/_app/inversiones/$id");

export function AssetPage() {
  const { id } = assetRoute.useParams();
  const { data: portfolio } = useSuspenseQuery(portfolioQuery);
  const { data: assets } = useSuspenseQuery(assetsQuery);
  const { data: brokers } = useSuspenseQuery(brokersQuery);
  const holding = portfolio.holdings.find((h) => h.id === id);
  const asset = assets.find((a) => a.id === id);
  // El loader ya lo verificó, pero el activo puede borrarse con la pantalla abierta.
  if (!holding || !asset) return <NotFound />;
  return (
    <>
      <BackLink to="/inversiones" label="Inversiones" />
      <AssetDetail
        holding={holding}
        asset={asset}
        assets={assets}
        brokers={brokers}
        mep={portfolio.fx.mep}
      />
      <Section title="Operaciones" className="mt-5">
        <OperationsList assets={assets} brokers={brokers} assetId={id} />
      </Section>
    </>
  );
}

export function AssetsPage() {
  const { data: assets } = useSuspenseQuery(assetsQuery);
  const { data: settings } = useSuspenseQuery(settingsQuery);
  return (
    <>
      <BackLink to="/inversiones" label="Inversiones" />
      <PageHeader
        title="Activos y objetivos"
        description="Qué tenés, cuánto querés de cada uno y los ratios de tus CEDEARs."
      />
      <AssetsManager assets={assets} driftThresholdPts={settings.driftThresholdPts} />
    </>
  );
}

export function OperationsPage() {
  const { data: assets } = useSuspenseQuery(assetsQuery);
  const { data: brokers } = useSuspenseQuery(brokersQuery);
  return (
    <>
      <BackLink to="/inversiones" label="Inversiones" />
      <PageHeader
        title="Operaciones"
        description="Historial de compras y ventas."
        action={<NewOperationButton assets={assets} brokers={brokers} />}
      />
      <Section>
        <OperationsList assets={assets} brokers={brokers} />
      </Section>
    </>
  );
}
