// Formateo es-AR: punto de miles, coma decimal. Los números se muestran con dígitos tabulares (CSS).

type Num = number | string | { toString(): string };

const toNum = (v: Num): number => (typeof v === "number" ? v : Number(v.toString()));

const cache = new Map<string, Intl.NumberFormat>();
function nf(key: string, opts: Intl.NumberFormatOptions) {
  let f = cache.get(key);
  if (!f) {
    f = new Intl.NumberFormat("es-AR", opts);
    cache.set(key, f);
  }
  return f;
}

export function formatMoney(
  v: Num,
  currency: "USD" | "ARS",
  opts: { decimals?: number; signed?: boolean; compact?: boolean } = {},
): string {
  const n = toNum(v);
  const decimals = opts.decimals ?? 2;
  const abs = Math.abs(n);
  const body = opts.compact
    ? nf(`c${decimals}`, { notation: "compact", maximumFractionDigits: 1 }).format(abs)
    : nf(`m${decimals}`, {
        minimumFractionDigits: decimals,
        maximumFractionDigits: decimals,
      }).format(abs);
  const prefix = currency === "USD" ? "US$ " : "$ ";
  const sign = n < 0 ? "−" : opts.signed && n > 0 ? "+" : "";
  return `${sign}${prefix}${body}`;
}

export function formatNumber(v: Num, decimals = 2, maxDecimals = decimals): string {
  const n = toNum(v);
  const s = nf(`n${decimals}-${maxDecimals}`, {
    minimumFractionDigits: decimals,
    maximumFractionDigits: maxDecimals,
  }).format(Math.abs(n));
  return n < 0 ? `−${s}` : s;
}

/** Cantidades: hasta 8 decimales para cripto, sin ceros de relleno. */
export function formatQty(v: Num): string {
  return formatNumber(v, 0, 8);
}

export function formatPct(v: Num, opts: { signed?: boolean; decimals?: number } = {}): string {
  const n = toNum(v);
  const d = opts.decimals ?? 2;
  const body = nf(`p${d}`, { minimumFractionDigits: d, maximumFractionDigits: d }).format(
    Math.abs(n),
  );
  const sign = n < 0 ? "−" : opts.signed && n > 0 ? "+" : "";
  return `${sign}${body}%`;
}

const dateFmt = new Intl.DateTimeFormat("es-AR", {
  day: "2-digit",
  month: "short",
  year: "numeric",
  timeZone: "UTC",
});
const monthFmt = new Intl.DateTimeFormat("es-AR", {
  month: "long",
  year: "numeric",
  timeZone: "UTC",
});
const shortMonthFmt = new Intl.DateTimeFormat("es-AR", { month: "short", timeZone: "UTC" });

/** Fechas "calendario" (YYYY-MM-DD) se interpretan en UTC para no correrse un día. */
export function formatDate(isoDate: string): string {
  return dateFmt.format(new Date(`${isoDate.slice(0, 10)}T00:00:00Z`)).replace(/\./g, "");
}

export function formatMonth(yyyyMm: string): string {
  const s = monthFmt.format(new Date(`${yyyyMm}-01T00:00:00Z`));
  return s.charAt(0).toUpperCase() + s.slice(1);
}

export function formatShortMonth(yyyyMm: string): string {
  return shortMonthFmt.format(new Date(`${yyyyMm}-01T00:00:00Z`)).replace(".", "");
}

export function formatRelative(iso: string, now = new Date()): string {
  const diffMin = Math.round((now.getTime() - new Date(iso).getTime()) / 60000);
  if (diffMin < 1) return "recién";
  if (diffMin < 60) return `hace ${diffMin} min`;
  const h = Math.round(diffMin / 60);
  if (h < 24) return `hace ${h} h`;
  const d = Math.round(h / 24);
  return `hace ${d} d`;
}

const dayMonthFmt = new Intl.DateTimeFormat("es-AR", {
  day: "numeric",
  month: "short",
  timeZone: "UTC",
});

/** "5 sep" — para ejes de gráficos. */
export function formatDayMonth(isoDate: string): string {
  return dayMonthFmt
    .format(new Date(`${isoDate.slice(0, 10)}T00:00:00Z`))
    .replace(/\./g, "")
    .replace(" de ", " ");
}
