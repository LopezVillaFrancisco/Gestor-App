import { Decimal, safeDiv, sum, ZERO } from "@/lib/money";

export type HoldingValue = { assetId: string; valueUsd: Decimal; priceUsd: Decimal | null };
export type Target = { assetId: string; targetPct: Decimal }; // 0-100

export type DriftRow = {
  assetId: string;
  currentPct: Decimal;
  targetPct: Decimal;
  /** actual − objetivo, en puntos porcentuales */
  driftPts: Decimal;
  alert: boolean;
};

/** Distribución actual vs. objetivo, con alerta cuando |desvío| > umbral. */
export function allocationDrift(
  holdings: HoldingValue[],
  targets: Target[],
  thresholdPts: Decimal,
): DriftRow[] {
  const total = sum(holdings.map((h) => h.valueUsd));
  const ids = new Set([...holdings.map((h) => h.assetId), ...targets.map((t) => t.assetId)]);
  const rows: DriftRow[] = [];
  for (const assetId of ids) {
    const value = holdings.find((h) => h.assetId === assetId)?.valueUsd ?? ZERO;
    const targetPct = targets.find((t) => t.assetId === assetId)?.targetPct ?? ZERO;
    const currentPct = safeDiv(value, total).times(100);
    const driftPts = currentPct.minus(targetPct);
    rows.push({
      assetId,
      currentPct,
      targetPct,
      driftPts,
      alert: !total.isZero() && driftPts.abs().greaterThan(thresholdPts),
    });
  }
  return rows.sort(
    (a, b) => b.targetPct.comparedTo(a.targetPct) || b.currentPct.comparedTo(a.currentPct),
  );
}

export type ContributionSuggestion = {
  assetId: string;
  amountUsd: Decimal;
  /** Unidades aproximadas (redondeo hacia abajo) si hay precio */
  approxUnits: Decimal | null;
};

/**
 * Sugiere cómo repartir un aporte nuevo para acercarse al objetivo SIN vender.
 * 1) Calcula el faltante de cada activo contra el objetivo sobre el total post-aporte.
 * 2) Si el aporte cubre todos los faltantes, los completa y reparte el resto según el objetivo.
 * 3) Si no, reparte el aporte en proporción a los faltantes.
 */
export function suggestContribution(
  holdings: HoldingValue[],
  targets: Target[],
  amountUsd: Decimal,
): ContributionSuggestion[] {
  const validTargets = targets.filter((t) => t.targetPct.greaterThan(0));
  if (amountUsd.lessThanOrEqualTo(0) || validTargets.length === 0) return [];

  const targetSum = sum(validTargets.map((t) => t.targetPct));
  const weights = validTargets.map((t) => ({
    assetId: t.assetId,
    w: safeDiv(t.targetPct, targetSum),
  }));
  const current = sum(holdings.map((h) => h.valueUsd));
  const newTotal = current.plus(amountUsd);

  const deficits = weights.map(({ assetId, w }) => {
    const value = holdings.find((h) => h.assetId === assetId)?.valueUsd ?? ZERO;
    const deficit = Decimal.max(ZERO, w.times(newTotal).minus(value));
    return { assetId, w, deficit };
  });
  const totalDeficit = sum(deficits.map((d) => d.deficit));

  let alloc: { assetId: string; amount: Decimal }[];
  if (totalDeficit.lessThanOrEqualTo(amountUsd)) {
    const rest = amountUsd.minus(totalDeficit);
    alloc = deficits.map((d) => ({ assetId: d.assetId, amount: d.deficit.plus(rest.times(d.w)) }));
  } else {
    alloc = deficits.map((d) => ({
      assetId: d.assetId,
      amount: amountUsd.times(safeDiv(d.deficit, totalDeficit)),
    }));
  }

  return alloc
    .filter((a) => a.amount.greaterThan("0.005"))
    .map((a) => {
      const price = holdings.find((h) => h.assetId === a.assetId)?.priceUsd ?? null;
      return {
        assetId: a.assetId,
        amountUsd: a.amount.toDecimalPlaces(2),
        approxUnits: price && price.greaterThan(0) ? a.amount.div(price).floor() : null,
      };
    })
    .sort((x, y) => y.amountUsd.comparedTo(x.amountUsd));
}
