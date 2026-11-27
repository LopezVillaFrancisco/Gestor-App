import { AnimatePresence, motion } from "framer-motion";
import { Sparkles } from "lucide-react";
import { useMemo, useState } from "react";
import { Field, Segmented } from "@/components/forms/field";
import { Section } from "@/components/layout/section";
import { Input } from "@/components/ui/input";
import { formatMoney, formatNumber } from "@/lib/format";
import { D, safeDiv } from "@/lib/money";
import { normalizeAmount } from "@/lib/parse";
import { suggestContribution } from "../domain/rebalance";
import type { PortfolioDTO } from "../types";

/** "¿A qué destino el próximo aporte?" — rebalanceo sin vender. */
export function ContributionPlanner({ p }: { p: PortfolioDTO }) {
  const [raw, setRaw] = useState("");
  const [currency, setCurrency] = useState<"USD" | "ARS">("USD");
  const mep = p.fx.mep ? D(p.fx.mep) : null;
  const hasTargets = p.holdings.some((h) => Number(h.targetPct) > 0);

  const amountUsd = useMemo(() => {
    const n = normalizeAmount(raw);
    if (!/^\d+(\.\d+)?$/.test(n)) return null;
    const v = D(n);
    if (currency === "ARS") return mep ? safeDiv(v, mep) : null;
    return v;
  }, [raw, currency, mep]);

  const suggestions = useMemo(() => {
    if (!amountUsd || amountUsd.lte(0)) return [];
    const holdings = p.holdings
      .filter((h) => !h.archived)
      .map((h) => ({
        assetId: h.id,
        valueUsd: D(h.valueUsd),
        priceUsd: h.priceUsd ? D(h.priceUsd) : null,
      }));
    const targets = p.holdings
      .filter((h) => !h.archived)
      .map((h) => ({ assetId: h.id, targetPct: D(h.targetPct) }));
    return suggestContribution(holdings, targets, amountUsd).map((s) => ({
      ...s,
      holding: p.holdings.find((h) => h.id === s.assetId)!,
    }));
  }, [amountUsd, p.holdings]);

  if (!hasTargets) return null;

  return (
    <Section
      id="aporte"
      title="Próximo aporte"
      description="Te sugerimos cómo repartirlo para acercarte al objetivo, sin vender."
    >
      <div className="grid gap-3 sm:grid-cols-[1fr_auto] sm:items-end">
        <Field label={`Monto a invertir (${currency})`}>
          {(f) => (
            <Input
              {...f}
              inputMode="decimal"
              placeholder={currency === "USD" ? "500" : "600.000"}
              value={raw}
              onChange={(e) => setRaw(e.target.value)}
              className="num text-lg font-semibold"
            />
          )}
        </Field>
        <Segmented
          name="Moneda del aporte"
          value={currency}
          onChange={setCurrency}
          options={[
            { value: "USD", label: "USD" },
            { value: "ARS", label: "ARS" },
          ]}
          className="sm:w-40"
        />
      </div>
      {currency === "ARS" && amountUsd ? (
        <p className="num mt-2 text-xs text-muted-foreground">
          ≈ {formatMoney(amountUsd.toNumber(), "USD")} al MEP de {formatMoney(p.fx.mep ?? 0, "ARS")}
        </p>
      ) : null}

      <AnimatePresence initial={false}>
        {suggestions.length > 0 ? (
          <motion.ul
            key="list"
            initial={{ opacity: 0, height: 0 }}
            animate={{ opacity: 1, height: "auto" }}
            exit={{ opacity: 0, height: 0 }}
            transition={{ duration: 0.25, ease: [0.22, 1, 0.36, 1] }}
            className="mt-4 grid gap-2 overflow-hidden"
            aria-live="polite"
          >
            {suggestions.map((s) => (
              <li
                key={s.assetId}
                className="flex items-center justify-between gap-3 rounded-2xl bg-surface-2 px-4 py-3"
              >
                <span className="flex items-center gap-2.5">
                  <span
                    aria-hidden
                    className="size-2.5 rounded-full"
                    style={{ background: s.holding.color }}
                  />
                  <span>
                    <span className="block font-semibold">{s.holding.symbol}</span>
                    {s.approxUnits && s.approxUnits.gt(0) ? (
                      <span className="num block text-xs text-muted-foreground">
                        ≈ {formatNumber(s.approxUnits.toNumber(), 0)} unidades
                      </span>
                    ) : null}
                  </span>
                </span>
                <span className="text-right">
                  <span className="num block font-bold">
                    {formatMoney(s.amountUsd.toNumber(), "USD")}
                  </span>
                  {mep ? (
                    <span className="num block text-xs text-muted-foreground">
                      {formatMoney(s.amountUsd.times(mep).toNumber(), "ARS", { decimals: 0 })}
                    </span>
                  ) : null}
                </span>
              </li>
            ))}
            <li className="flex items-center gap-1.5 px-1 pt-1 text-xs text-muted-foreground">
              <Sparkles aria-hidden className="size-3.5" /> Es una sugerencia matemática, no
              asesoramiento financiero.
            </li>
          </motion.ul>
        ) : null}
      </AnimatePresence>
    </Section>
  );
}
