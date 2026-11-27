import { formatMoney } from "@/lib/format";
import { cn } from "@/lib/utils";

type Props = {
  value: string | number;
  currency: "USD" | "ARS";
  decimals?: number;
  signed?: boolean;
  compact?: boolean;
  className?: string;
};

/** Monto con dígitos tabulares. */
export function Money({ value, currency, decimals, signed, compact, className }: Props) {
  return (
    <span className={cn("num whitespace-nowrap", className)}>
      {formatMoney(value, currency, { decimals, signed, compact })}
    </span>
  );
}
