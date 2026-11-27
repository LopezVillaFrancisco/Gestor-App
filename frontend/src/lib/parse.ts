/**
 * Normaliza un monto escrito a mano (formato es-AR o "internacional") a "1234.56".
 * - "150.000" / "1.500.000,50" → puntos como miles
 * - "1500,5" → coma decimal
 * - "12.5" → punto decimal (no es un patrón de miles)
 */
export function normalizeAmount(input: string): string {
  const s = input.trim().replace(/\s|\$|US/g, "");
  if (/^\d{1,3}(\.\d{3})+(,\d+)?$/.test(s)) return s.replace(/\./g, "").replace(",", ".");
  if (/^\d{1,3}(,\d{3})+(\.\d+)?$/.test(s)) return s.replace(/,/g, "");
  return s.replace(",", ".");
}

export function parseAmount(input: string): number | null {
  const n = normalizeAmount(input);
  return /^\d+(\.\d+)?$/.test(n) ? Number(n) : null;
}
