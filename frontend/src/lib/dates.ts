// Utilidades de fechas "calendario" (YYYY-MM-DD) en hora de Argentina.

export const AR_TZ = "America/Argentina/Buenos_Aires";

const isoFmt = new Intl.DateTimeFormat("en-CA", {
  timeZone: AR_TZ,
  year: "numeric",
  month: "2-digit",
  day: "2-digit",
});

/** Fecha de hoy en Argentina, YYYY-MM-DD. */
export function todayAR(now = new Date()): string {
  return isoFmt.format(now);
}

/** Convierte YYYY-MM-DD a Date (medianoche UTC), como la guarda Prisma en columnas @db.Date. */
export function dateOnly(iso: string): Date {
  return new Date(`${iso.slice(0, 10)}T00:00:00.000Z`);
}

/** Date de una columna @db.Date → YYYY-MM-DD. */
export function isoDate(d: Date): string {
  return d.toISOString().slice(0, 10);
}

export function addDays(iso: string, days: number): string {
  const d = dateOnly(iso);
  d.setUTCDate(d.getUTCDate() + days);
  return isoDate(d);
}

export function monthKey(iso: string): string {
  return iso.slice(0, 7);
}

/** Suma meses a un YYYY-MM. */
export function addMonths(yyyyMm: string, months: number): string {
  const [y, m] = yyyyMm.split("-").map(Number) as [number, number];
  const total = y * 12 + (m - 1) + months;
  const ny = Math.floor(total / 12);
  const nm = (total % 12) + 1;
  return `${ny}-${String(nm).padStart(2, "0")}`;
}

/** Primer y último día (YYYY-MM-DD) de un mes YYYY-MM. */
export function monthRange(yyyyMm: string): { from: string; to: string } {
  const next = addMonths(yyyyMm, 1);
  return { from: `${yyyyMm}-01`, to: addDays(`${next}-01`, -1) };
}

export const isIsoDate = (s: string) => /^\d{4}-\d{2}-\d{2}$/.test(s);
