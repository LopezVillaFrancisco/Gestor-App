// Color por activo: si el usuario no eligió uno, se asigna de la paleta de gráficos por orden.
export const CHART_VARS = [
  "var(--chart-1)",
  "var(--chart-2)",
  "var(--chart-3)",
  "var(--chart-4)",
  "var(--chart-5)",
  "var(--chart-6)",
];

export function assetColor(custom: string | null | undefined, index: number): string {
  return custom ?? CHART_VARS[index % CHART_VARS.length]!;
}
