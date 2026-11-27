import { Loader2 } from "lucide-react";
import { useState } from "react";
import { Field, NativeSelect, Segmented } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ApiError, useApiMutation } from "@/hooks/use-api-mutation";
import { ASSET_TYPE_LABEL, ASSET_TYPES } from "../labels";
import { saveAsset } from "../api";
import type { AssetDTO, AssetType } from "../types";

// Atajos para los activos más comunes. El ratio se completa a mano: verificalo en BYMA/tu broker.
const PRESETS: {
  symbol: string;
  name: string;
  type: AssetType;
  underlying?: string;
  coingeckoId?: string;
}[] = [
  { symbol: "SPY", name: "SPDR S&P 500 ETF", type: "CEDEAR", underlying: "SPY" },
  { symbol: "QQQ", name: "Invesco QQQ (Nasdaq 100)", type: "CEDEAR", underlying: "QQQ" },
  { symbol: "MCD", name: "McDonald's", type: "CEDEAR", underlying: "MCD" },
  { symbol: "IBIT", name: "iShares Bitcoin Trust", type: "CEDEAR", underlying: "IBIT" },
  { symbol: "BTC", name: "Bitcoin", type: "CRYPTO", coingeckoId: "bitcoin" },
  { symbol: "ETH", name: "Ethereum", type: "CRYPTO", coingeckoId: "ethereum" },
];

type V = {
  symbol: string;
  name: string;
  type: AssetType;
  market: "BYMA" | "US";
  underlyingSymbol: string;
  cedearRatio: string;
  coingeckoId: string;
};

export function AssetForm({
  initial,
  existing,
  onDone,
}: {
  initial?: AssetDTO;
  existing: string[];
  onDone: () => void;
}) {
  const [v, setV] = useState<V>({
    symbol: initial?.symbol ?? "",
    name: initial?.name ?? "",
    type: initial?.type ?? "CEDEAR",
    market: initial?.market === "US" ? "US" : "BYMA",
    underlyingSymbol: initial?.underlyingSymbol ?? "",
    cedearRatio: initial?.cedearRatio ?? "",
    coingeckoId: initial?.coingeckoId ?? "",
  });
  const set = <K extends keyof V>(k: K, val: V[K]) => setV((s) => ({ ...s, [k]: val }));
  const save = useApiMutation(saveAsset, {
    successMessage: initial ? "Activo actualizado" : "Activo agregado",
    onSuccess: onDone,
  });
  const fe = save.error instanceof ApiError ? (save.error.fieldErrors ?? {}) : {};
  const err = (k: string) => fe[k]?.[0];
  const presets = PRESETS.filter((p) => !existing.includes(p.symbol));

  return (
    <form
      noValidate
      className="grid gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate({
          ...(initial ? { id: initial.id } : {}),
          ...v,
          market: v.type === "STOCK" || v.type === "ETF" ? v.market : undefined,
        });
      }}
    >
      {!initial && presets.length > 0 ? (
        <div>
          <p className="mb-2 text-label text-muted-foreground">Atajos</p>
          <div className="flex flex-wrap gap-2">
            {presets.map((p) => (
              <button
                key={p.symbol}
                type="button"
                onClick={() =>
                  setV((s) => ({
                    ...s,
                    symbol: p.symbol,
                    name: p.name,
                    type: p.type,
                    underlyingSymbol: p.underlying ?? "",
                    coingeckoId: p.coingeckoId ?? "",
                  }))
                }
                className="rounded-full border bg-card px-3 py-1.5 text-sm font-semibold transition-colors hover:border-primary hover:text-primary"
              >
                {p.symbol}
              </button>
            ))}
          </div>
        </div>
      ) : null}

      <Field label="Tipo">
        {(f) => (
          <NativeSelect
            {...f}
            value={v.type}
            onChange={(e) => set("type", e.target.value as AssetType)}
          >
            {ASSET_TYPES.map((t) => (
              <option key={t} value={t}>
                {ASSET_TYPE_LABEL[t]}
              </option>
            ))}
          </NativeSelect>
        )}
      </Field>
      <div className="grid grid-cols-[120px_1fr] gap-3">
        <Field label="Ticker" error={err("symbol")}>
          {(f) => (
            <Input
              {...f}
              value={v.symbol}
              onChange={(e) => set("symbol", e.target.value.toUpperCase())}
              autoCapitalize="characters"
              placeholder="SPY"
            />
          )}
        </Field>
        <Field label="Nombre" error={err("name")}>
          {(f) => (
            <Input
              {...f}
              value={v.name}
              onChange={(e) => set("name", e.target.value)}
              placeholder="SPDR S&P 500 ETF"
            />
          )}
        </Field>
      </div>

      {v.type === "CEDEAR" ? (
        <div className="grid grid-cols-2 gap-3">
          <Field label="Subyacente (EE.UU.)" error={err("underlyingSymbol")}>
            {(f) => (
              <Input
                {...f}
                value={v.underlyingSymbol}
                onChange={(e) => set("underlyingSymbol", e.target.value.toUpperCase())}
                placeholder="SPY"
              />
            )}
          </Field>
          <Field
            label="Ratio (CEDEARs por acción)"
            error={err("cedearRatio")}
            hint="Ej. 20 si 20 CEDEARs = 1 acción"
          >
            {(f) => (
              <Input
                {...f}
                inputMode="decimal"
                value={v.cedearRatio}
                onChange={(e) => set("cedearRatio", e.target.value)}
                className="num"
              />
            )}
          </Field>
        </div>
      ) : null}
      {v.type === "CRYPTO" ? (
        <Field
          label="Id de CoinGecko"
          error={err("coingeckoId")}
          hint="Figura en la URL de coingecko.com (ej. bitcoin)"
        >
          {(f) => (
            <Input
              {...f}
              value={v.coingeckoId}
              onChange={(e) => set("coingeckoId", e.target.value)}
              placeholder="bitcoin"
            />
          )}
        </Field>
      ) : null}
      {v.type === "STOCK" || v.type === "ETF" ? (
        <Field label="Mercado" error={err("market")}>
          {() => (
            <Segmented
              name="Mercado"
              value={v.market}
              onChange={(m) => set("market", m)}
              options={[
                { value: "BYMA", label: "BYMA (ARS)" },
                { value: "US", label: "EE.UU. (USD)" },
              ]}
            />
          )}
        </Field>
      ) : null}

      <Button type="submit" size="lg" disabled={save.isPending} className="mt-1 w-full">
        {save.isPending ? <Loader2 aria-hidden className="animate-spin" /> : null}
        {initial ? "Guardar cambios" : "Agregar activo"}
      </Button>
    </form>
  );
}
