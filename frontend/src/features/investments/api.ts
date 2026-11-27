import { queryOptions } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { AssetDTO, AssetType, OperationDTO, PortfolioDTO } from "./types";

// ───────────── Lecturas ─────────────

export const portfolioQuery = queryOptions({
  queryKey: ["portfolio"],
  queryFn: ({ signal }) => api.get<PortfolioDTO>("/v1/portfolio", undefined, signal),
  // Las cotizaciones cambian durante la rueda: se refresca cada 5 min con la pestaña visible.
  refetchInterval: 5 * 60_000,
  refetchIntervalInBackground: false,
});

export const assetsQuery = queryOptions({
  queryKey: ["assets"],
  queryFn: ({ signal }) => api.get<AssetDTO[]>("/v1/assets", undefined, signal),
});

export const brokersQuery = queryOptions({
  queryKey: ["brokers"],
  queryFn: ({ signal }) => api.get<string[]>("/v1/brokers", undefined, signal),
});

export const operationsQuery = (assetId?: string) =>
  queryOptions({
    queryKey: ["operations", assetId ?? "all"],
    queryFn: ({ signal }) => api.get<OperationDTO[]>("/v1/operations", { assetId }, signal),
  });

export type FxForDate = { rate: string | null; date: string; type: "MEP" | "CCL" | "OFICIAL" };

export const fxForDate = (date: string, type: FxForDate["type"] = "MEP") =>
  api.get<FxForDate>("/v1/fx", { date, type });

// ───────────── Escrituras ─────────────

export type OperationInput = {
  date: string;
  assetId: string;
  side: "BUY" | "SELL";
  quantity: string;
  price: string;
  currency: "ARS" | "USD";
  commission?: string;
  /** Vacío: el servidor usa la cotización de esa fecha. */
  fxRate?: string;
  fxType?: "MEP" | "CCL" | "OFICIAL";
  broker?: string;
  note?: string;
};

export const createOperation = (input: OperationInput) =>
  api.post<{ id: string }>("/v1/operations", input);
export const updateOperation = ({ id, ...input }: OperationInput & { id: string }) =>
  api.put<{ id: string }>(`/v1/operations/${id}`, input);
export const deleteOperation = ({ id }: { id: string }) => api.delete(`/v1/operations/${id}`);

export type AssetInput = {
  symbol: string;
  name: string;
  type: AssetType;
  market?: "BYMA" | "US" | "CRYPTO";
  underlyingSymbol?: string;
  cedearRatio?: string;
  coingeckoId?: string;
  color?: string;
};

export const createAsset = (input: AssetInput) => api.post<{ id: string }>("/v1/assets", input);
export const updateAsset = ({ id, ...input }: AssetInput & { id: string }) =>
  api.put<{ id: string }>(`/v1/assets/${id}`, input);
export const setAssetArchived = ({ id, archived }: { id: string; archived: boolean }) =>
  api.patch(`/v1/assets/${id}/archive`, { archived });
export const deleteAsset = ({ id }: { id: string }) => api.delete(`/v1/assets/${id}`);

export const saveTargets = (rows: { assetId: string; targetPct: string }[]) =>
  api.put("/v1/targets", rows);

export type RatioChangeInput = {
  assetId: string;
  effectiveDate: string;
  oldRatio: string;
  newRatio: string;
  note?: string;
};

export const addRatioChange = ({ assetId, ...input }: RatioChangeInput) =>
  api.post<{ id: string }>(`/v1/assets/${assetId}/ratio-changes`, input);
export const deleteRatioChange = ({ id }: { id: string }) => api.delete(`/v1/ratio-changes/${id}`);

export { saveInvestmentSettings } from "@/features/settings/api";

/** Alta o edición según venga `id` (el mismo formulario sirve para las dos). */
export const saveOperation = ({ id, ...input }: OperationInput & { id?: string }) =>
  id ? updateOperation({ id, ...input }) : createOperation(input);
export const saveAsset = ({ id, ...input }: AssetInput & { id?: string }) =>
  id ? updateAsset({ id, ...input }) : createAsset(input);
