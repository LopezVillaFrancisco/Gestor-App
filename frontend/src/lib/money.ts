import Decimal from "decimal.js";

// Precisión alta para cálculos intermedios; el redondeo se hace solo al mostrar.
Decimal.set({ precision: 40, rounding: Decimal.ROUND_HALF_EVEN });

export { Decimal };
export type Numeric = Decimal | string | number;

export const ZERO = new Decimal(0);

/** Crea un Decimal desde string/number/Decimal (o cualquier Decimal de Prisma vía toString). */
export function D(v: Numeric | { toString(): string } | null | undefined): Decimal {
  if (v === null || v === undefined) return ZERO;
  if (v instanceof Decimal) return v;
  return new Decimal(typeof v === "number" || typeof v === "string" ? v : v.toString());
}

export function sum(values: Decimal[]): Decimal {
  return values.reduce((acc, v) => acc.plus(v), ZERO);
}

/** División segura: devuelve 0 si el divisor es 0. */
export function safeDiv(a: Decimal, b: Decimal): Decimal {
  return b.isZero() ? ZERO : a.div(b);
}

/** Serializa para el cliente (los Decimal viajan como string). */
export function ser(v: Decimal, dp = 10): string {
  return v.toDecimalPlaces(dp).toFixed();
}

export type CurrencyCode = "ARS" | "USD";

/** Convierte un monto en `currency` a USD usando `fxRate` (ARS por USD). */
export function toUsd(amount: Decimal, currency: CurrencyCode, fxRate: Decimal): Decimal {
  return currency === "USD" ? amount : safeDiv(amount, fxRate);
}

/** Convierte un monto en `currency` a ARS usando `fxRate` (ARS por USD). */
export function toArs(amount: Decimal, currency: CurrencyCode, fxRate: Decimal): Decimal {
  return currency === "ARS" ? amount : amount.times(fxRate);
}
