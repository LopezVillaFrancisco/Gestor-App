import { describe, expect, it } from "vitest";
import { D, sum } from "@/lib/money";
import { allocationDrift, suggestContribution } from "./rebalance";

const holdings = [
  { assetId: "SPY", valueUsd: D(500), priceUsd: D(13) },
  { assetId: "QQQ", valueUsd: D(300), priceUsd: D(39) },
  { assetId: "IBIT", valueUsd: D(200), priceUsd: D(5) },
];
const targets = [
  { assetId: "SPY", targetPct: D(50) },
  { assetId: "QQQ", targetPct: D(40) },
  { assetId: "IBIT", targetPct: D(10) },
];

describe("allocationDrift", () => {
  it("calcula % actual, desvío y alertas por umbral", () => {
    const rows = allocationDrift(holdings, targets, D(5));
    const by = Object.fromEntries(rows.map((r) => [r.assetId, r]));
    expect(by.SPY!.currentPct.toFixed()).toBe("50");
    expect(by.SPY!.alert).toBe(false);
    expect(by.QQQ!.driftPts.toFixed()).toBe("-10");
    expect(by.QQQ!.alert).toBe(true);
    expect(by.IBIT!.driftPts.toFixed()).toBe("10");
    expect(by.IBIT!.alert).toBe(true);
  });

  it("incluye activos con objetivo pero sin tenencia", () => {
    const rows = allocationDrift([], [{ assetId: "MCD", targetPct: D(20) }], D(5));
    expect(rows[0]!.currentPct.toFixed()).toBe("0");
    expect(rows[0]!.alert).toBe(false); // sin cartera no hay alerta
  });
});

describe("suggestContribution", () => {
  it("destina el aporte a los activos por debajo del objetivo", () => {
    const s = suggestContribution(holdings, targets, D(100));
    // total post-aporte = 1100; QQQ objetivo 440 → faltan 140; SPY 550 → faltan 50; IBIT sobra
    expect(s.map((x) => x.assetId)).toEqual(["QQQ", "SPY"]);
    expect(sum(s.map((x) => x.amountUsd)).toFixed()).toBe("100");
    expect(s.find((x) => x.assetId === "IBIT")).toBeUndefined();
  });

  it("si el aporte cubre los faltantes, reparte el resto según el objetivo", () => {
    const s = suggestContribution(holdings, targets, D(1000));
    const by = Object.fromEntries(s.map((x) => [x.assetId, x.amountUsd.toFixed()]));
    // total 2000 → SPY 1000 (+500), QQQ 800 (+500), IBIT 200 (+0)
    expect(by).toEqual({ SPY: "500", QQQ: "500" });
  });

  it("calcula unidades aproximadas con el precio", () => {
    const s = suggestContribution(holdings, targets, D(100));
    const qqq = s.find((x) => x.assetId === "QQQ")!;
    expect(qqq.approxUnits?.toFixed()).toBe(qqq.amountUsd.div(39).floor().toFixed());
  });

  it("sin objetivos o aporte no positivo no sugiere nada", () => {
    expect(suggestContribution(holdings, [], D(100))).toEqual([]);
    expect(suggestContribution(holdings, targets, D(0))).toEqual([]);
  });

  it("con cartera vacía reparte según el objetivo", () => {
    const s = suggestContribution([], targets, D(200));
    const by = Object.fromEntries(s.map((x) => [x.assetId, x.amountUsd.toFixed()]));
    expect(by).toEqual({ SPY: "100", QQQ: "80", IBIT: "20" });
  });
});
