import { AlertCircle, ChevronRight, Clock } from "lucide-react";
import { Link } from "@tanstack/react-router";
import { Delta } from "@/components/finance/delta";
import { Money } from "@/components/finance/money";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { formatQty, formatRelative } from "@/lib/format";
import { ASSET_TYPE_LABEL } from "../labels";
import type { HoldingDTO } from "../types";

export function AssetAvatar({ symbol, color }: { symbol: string; color: string }) {
  return (
    <span
      aria-hidden
      className="grid size-11 shrink-0 place-items-center rounded-2xl text-[11px] font-bold tracking-tight text-foreground ring-1 ring-inset"
      style={{
        background: `color-mix(in oklab, ${color} 18%, transparent)`,
        ["--tw-ring-color" as string]: `color-mix(in oklab, ${color} 45%, transparent)`,
      }}
    >
      {symbol.slice(0, 4)}
    </span>
  );
}

function StaleBadge({ h }: { h: HoldingDTO }) {
  if (!h.quote?.stale && h.priceUsd) return null;
  const text = h.priceUsd
    ? `Último precio ${formatRelative(h.quote!.asOf)} (no se pudo actualizar)`
    : "Sin precio disponible: se valúa al costo";
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span className="inline-flex items-center text-warning" tabIndex={0} aria-label={text}>
          {h.priceUsd ? (
            <Clock aria-hidden className="size-3.5" />
          ) : (
            <AlertCircle aria-hidden className="size-3.5" />
          )}
        </span>
      </TooltipTrigger>
      <TooltipContent>{text}</TooltipContent>
    </Tooltip>
  );
}

export function HoldingsList({ holdings }: { holdings: HoldingDTO[] }) {
  return (
    <ul className="-mx-2 divide-y divide-border">
      {holdings.map((h) => (
        <li key={h.id}>
          <Link
            to="/inversiones/$id"
            params={{ id: h.id }}
            className="group flex items-center gap-3 rounded-2xl px-2 py-3 transition-colors hover:bg-muted/60"
          >
            <AssetAvatar symbol={h.symbol} color={h.color} />
            <div className="min-w-0 flex-1">
              <p className="flex items-center gap-1.5 font-semibold">
                <span className="truncate">{h.symbol}</span>
                <StaleBadge h={h} />
                {h.error ? (
                  <AlertCircle aria-label={h.error} className="size-3.5 text-loss" />
                ) : null}
              </p>
              <p className="num truncate text-xs text-muted-foreground">
                {formatQty(h.quantity)} · {ASSET_TYPE_LABEL[h.type]}
              </p>
            </div>
            <div className="text-right">
              <p className="font-bold">
                <Money value={h.valueUsd} currency="USD" />
              </p>
              <Delta value={h.unrealizedPct} className="text-xs" />
            </div>
            <ChevronRight
              aria-hidden
              className="size-4 text-muted-foreground transition-transform group-hover:translate-x-0.5"
            />
          </Link>
        </li>
      ))}
    </ul>
  );
}
