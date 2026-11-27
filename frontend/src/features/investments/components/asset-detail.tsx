import { Clock } from "lucide-react";
import { Delta } from "@/components/finance/delta";
import { Money } from "@/components/finance/money";
import { Stat } from "@/components/layout/section";
import { Notice } from "@/components/feedback/states";
import { formatMoney, formatPct, formatQty, formatRelative } from "@/lib/format";
import { ASSET_TYPE_LABEL } from "../labels";
import type { AssetDTO, HoldingDTO } from "../types";
import { AssetAvatar } from "./holdings-list";
import { NewOperationButton } from "./new-operation-button";

const SOURCE_LABEL: Record<string, string> = {
  data912: "data912",
  "finnhub-underlying": "Finnhub (subyacente / ratio)",
  finnhub: "Finnhub",
  coingecko: "CoinGecko",
};

export function AssetDetail({
  holding: h,
  asset,
  assets,
  brokers,
  mep,
}: {
  holding: HoldingDTO;
  asset: AssetDTO;
  assets: AssetDTO[];
  brokers: string[];
  mep: string | null;
}) {
  return (
    <div className="animate-in duration-500 ease-soft fade-in slide-in-from-bottom-2">
      <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <AssetAvatar symbol={h.symbol} color={h.color} />
          <div>
            <h1 className="text-title">{h.symbol}</h1>
            <p className="text-sm text-muted-foreground">
              {h.name} · {ASSET_TYPE_LABEL[h.type]}
              {asset.type === "CEDEAR" && asset.cedearRatio
                ? ` · ratio ${formatQty(asset.cedearRatio)}:1 (${asset.underlyingSymbol})`
                : ""}
            </p>
          </div>
        </div>
        <NewOperationButton assets={assets} brokers={brokers} defaultAssetId={h.id} />
      </div>

      {h.error ? (
        <Notice tone="danger" className="mb-4">
          {h.error} Revisá las operaciones de este activo.
        </Notice>
      ) : null}

      <div className="card-surface p-5 sm:p-6">
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <p className="text-label text-muted-foreground">Valor actual</p>
            <p className="mt-1 text-[2rem] leading-none font-bold tracking-tight">
              <Money value={h.valueUsd} currency="USD" />
            </p>
            {h.valueArs ? (
              <p className="mt-1.5 text-sm text-muted-foreground">
                ≈ <Money value={h.valueArs} currency="ARS" decimals={0} />
              </p>
            ) : null}
          </div>
          <div className="flex flex-col items-end gap-1">
            <Delta value={h.unrealizedUsd} kind="money" variant="pill" />
            <Delta value={h.unrealizedPct} className="text-sm" />
          </div>
        </div>

        <dl className="mt-6 grid grid-cols-2 gap-x-4 gap-y-5 border-t pt-5 sm:grid-cols-4">
          <Stat label="Cantidad">
            <span className="num">{formatQty(h.quantity)}</span>
          </Stat>
          <Stat label="Costo promedio">
            <Money
              value={h.avgCostUsd}
              currency="USD"
              decimals={Number(h.avgCostUsd) < 1 ? 4 : 2}
            />
          </Stat>
          <Stat
            label="Precio actual"
            hint={h.priceArs ? formatMoney(h.priceArs, "ARS") : undefined}
          >
            {h.priceUsd ? (
              <Money value={h.priceUsd} currency="USD" decimals={Number(h.priceUsd) < 1 ? 4 : 2} />
            ) : (
              "—"
            )}
          </Stat>
          <Stat label="Hoy">{h.dayChangePct ? <Delta value={h.dayChangePct} /> : "—"}</Stat>
          <Stat label="Costo total">
            <Money value={h.costBasisUsd} currency="USD" />
          </Stat>
          <Stat label="No realizada">
            <Delta value={h.unrealizedUsd} kind="money" />
          </Stat>
          <Stat label="Realizada">
            <Delta value={h.realizedUsd} kind="money" />
          </Stat>
          <Stat label="Peso / objetivo">
            <span className="num">
              {formatPct(h.currentPct, { decimals: 1 })} / {formatPct(h.targetPct, { decimals: 1 })}
            </span>
          </Stat>
        </dl>

        {h.quote ? (
          <p className="mt-5 flex items-center gap-1.5 text-xs text-muted-foreground">
            <Clock aria-hidden className="size-3.5" />
            Precio de {SOURCE_LABEL[h.quote.source] ?? h.quote.source},{" "}
            {formatRelative(h.quote.asOf)}
            {h.quote.stale ? " · no se pudo actualizar" : ""}
            {mep ? ` · MEP ${formatMoney(mep, "ARS", { decimals: 0 })}` : ""}
          </p>
        ) : (
          <p className="mt-5 text-xs text-muted-foreground">
            Sin precio disponible: se valúa al costo.
          </p>
        )}
      </div>
    </div>
  );
}
