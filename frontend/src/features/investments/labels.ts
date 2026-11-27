// Etiquetas de UI (sin dependencias: se usan en componentes cliente).
export const ASSET_TYPES = ["CEDEAR", "STOCK", "ETF", "CRYPTO"] as const;
export const ASSET_TYPE_LABEL: Record<(typeof ASSET_TYPES)[number], string> = {
  CEDEAR: "CEDEAR",
  STOCK: "Acción",
  ETF: "ETF",
  CRYPTO: "Cripto",
};
