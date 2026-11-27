// DTOs serializables (los Decimal viajan como string).

export type AssetType = "CEDEAR" | "STOCK" | "ETF" | "CRYPTO";

export type HoldingDTO = {
  id: string;
  symbol: string;
  name: string;
  type: AssetType;
  market: "BYMA" | "US" | "CRYPTO";
  color: string;
  archived: boolean;
  quantity: string;
  avgCostUsd: string;
  costBasisUsd: string;
  valueUsd: string;
  valueArs: string | null;
  unrealizedUsd: string;
  unrealizedPct: string;
  realizedUsd: string;
  dayChangePct: string | null;
  priceUsd: string | null;
  priceArs: string | null;
  quote: { asOf: string; source: string; stale: boolean } | null;
  targetPct: string;
  currentPct: string;
  driftPts: string;
  alert: boolean;
  operationsCount: number;
  /** Error de cálculo (ej. venta mayor a la tenencia) */
  error: string | null;
};

export type FxDTO = {
  mep: string | null;
  ccl: string | null;
  oficial: string | null;
  date: string | null;
  fetchedAt: string | null;
  error: string | null;
};

export type PortfolioDTO = {
  generatedAt: string;
  fx: FxDTO;
  totals: {
    valueUsd: string;
    valueArs: string | null;
    netContributedUsd: string;
    costBasisUsd: string;
    unrealizedUsd: string;
    unrealizedPct: string;
    realizedUsd: string;
    totalGainUsd: string;
    totalGainPct: string;
    dayChangeUsd: string;
    dayChangePct: string;
  };
  holdings: HoldingDTO[];
  driftThresholdPts: string;
  alerts: number;
  hasStaleQuotes: boolean;
  history: { date: string; valueUsd: string; investedUsd: string }[];
};

export type OperationDTO = {
  id: string;
  date: string;
  assetId: string;
  symbol: string;
  side: "BUY" | "SELL";
  quantity: string;
  price: string;
  currency: "ARS" | "USD";
  commission: string;
  fxRate: string;
  fxType: "MEP" | "CCL" | "OFICIAL";
  broker: string | null;
  note: string | null;
  totalUsd: string;
};

export type AssetDTO = {
  id: string;
  symbol: string;
  name: string;
  type: AssetType;
  market: "BYMA" | "US" | "CRYPTO";
  underlyingSymbol: string | null;
  cedearRatio: string | null;
  coingeckoId: string | null;
  color: string;
  archived: boolean;
  targetPct: string;
  operationsCount: number;
  ratioChanges: {
    id: string;
    effectiveDate: string;
    oldRatio: string;
    newRatio: string;
    note: string | null;
  }[];
};
