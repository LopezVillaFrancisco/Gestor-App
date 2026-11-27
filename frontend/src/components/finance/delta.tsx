import { ArrowDownRight, ArrowUpRight, Minus } from "lucide-react";
import { formatMoney, formatPct } from "@/lib/format";
import { cn } from "@/lib/utils";

type Props = {
  /** Valor numérico que define el signo (monto o %) */
  value: string | number;
  kind?: "pct" | "money";
  currency?: "USD" | "ARS";
  /** Estilo "pill" con fondo suave */
  variant?: "text" | "pill" | "onHero";
  className?: string;
  decimals?: number;
};

/**
 * Ganancia/pérdida: color + signo + ícono (nunca solo color).
 * El texto accesible dice explícitamente "sube" / "baja".
 */
export function Delta({
  value,
  kind = "pct",
  currency = "USD",
  variant = "text",
  className,
  decimals,
}: Props) {
  const n = Number(value);
  const dir = n > 0 ? "up" : n < 0 ? "down" : "flat";
  const Icon = dir === "up" ? ArrowUpRight : dir === "down" ? ArrowDownRight : Minus;
  const label =
    kind === "pct"
      ? formatPct(n, { signed: true, decimals })
      : formatMoney(n, currency, { signed: true, decimals });

  const tone =
    variant === "onHero"
      ? "text-hero-foreground"
      : dir === "up"
        ? "text-gain"
        : dir === "down"
          ? "text-loss"
          : "text-muted-foreground";
  const pill =
    variant === "pill"
      ? cn(
          "rounded-full px-2 py-0.5",
          dir === "up" ? "bg-gain-soft" : dir === "down" ? "bg-loss-soft" : "bg-muted",
        )
      : variant === "onHero"
        ? "rounded-full bg-white/15 px-2 py-0.5"
        : "";

  return (
    <span
      className={cn(
        "num inline-flex items-center gap-0.5 font-semibold whitespace-nowrap",
        tone,
        pill,
        className,
      )}
    >
      <Icon aria-hidden className="size-[1.05em] shrink-0" strokeWidth={2.5} />
      <span className="sr-only">
        {dir === "up" ? "Sube" : dir === "down" ? "Baja" : "Sin cambios"}
      </span>
      {label}
    </span>
  );
}
