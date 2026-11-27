import { queryOptions } from "@tanstack/react-query";
import { api } from "@/lib/api";
import { D, type Decimal } from "@/lib/money";
import { projectionInputsSchema, type ProjectionInputs } from "./schemas";

export type CryptoScenario = "bear" | "base" | "bull";

export type ProjectionYear = {
  year: number;
  monthlyContribution: Decimal;
  contributedThisYear: Decimal;
  /** Capital inicial + aportes acumulados */
  contributed: Decimal;
  value: Decimal;
  /** value − contributed */
  generated: Decimal;
  /** Valor en dólares de hoy */
  realValue: Decimal;
  /** Renta anual con la tasa de retiro (nominal) */
  annualIncome: Decimal;
  /** Renta mensual en dólares de hoy */
  monthlyIncomeReal: Decimal;
};

export type ProjectionResult = {
  weightedReturnPct: Decimal;
  years: ProjectionYear[];
  final: ProjectionYear;
};

export type ProjectionStart = {
  defaults: ProjectionInputs;
  /** Datos reales usados como punto de partida */
  real: { portfolioUsd: number; monthlyInvestUsd: number; hasTargets: boolean };
  scenarios: { id: string; name: string; inputs: ProjectionInputs; updatedAt: string }[];
};

// La API manda los decimales como texto; la calculadora trabaja con números en los inputs.
type Raw<T> = { [K in keyof T]: T[K] extends number ? number | string : T[K] };
type RawStart = {
  defaults: unknown;
  real: Raw<ProjectionStart["real"]>;
  scenarios: { id: string; name: string; inputs: unknown; updatedAt: string }[];
};
type YearDTO = { year: number } & Record<Exclude<keyof ProjectionYear, "year">, string>;
type ResultDTO = { weightedReturnPct: string; years: YearDTO[]; final: YearDTO };

/** z.coerce del schema convierte "1234.5" en número y descarta escenarios guardados que ya no validan. */
const parseInputs = (raw: unknown) => projectionInputsSchema.safeParse(raw);

export const projectionsQuery = queryOptions({
  queryKey: ["projections"],
  queryFn: async ({ signal }): Promise<ProjectionStart> => {
    const r = await api.get<RawStart>("/v1/projections", undefined, signal);
    return {
      defaults: projectionInputsSchema.parse(r.defaults),
      real: {
        portfolioUsd: Number(r.real.portfolioUsd),
        monthlyInvestUsd: Number(r.real.monthlyInvestUsd),
        hasTargets: r.real.hasTargets,
      },
      scenarios: r.scenarios.flatMap((s) => {
        const p = parseInputs(s.inputs);
        return p.success ? [{ ...s, inputs: p.data }] : [];
      }),
    };
  },
});

const toYear = (y: YearDTO): ProjectionYear => ({
  year: y.year,
  monthlyContribution: D(y.monthlyContribution),
  contributedThisYear: D(y.contributedThisYear),
  contributed: D(y.contributed),
  value: D(y.value),
  generated: D(y.generated),
  realValue: D(y.realValue),
  annualIncome: D(y.annualIncome),
  monthlyIncomeReal: D(y.monthlyIncomeReal),
});

/** El cálculo lo hace la API (internal/projection en Go): un solo lugar con la fórmula. */
export const simulateQuery = (inputs: ProjectionInputs | null) =>
  queryOptions({
    queryKey: ["projections", "simulate", inputs],
    queryFn: async ({ signal }): Promise<ProjectionResult> => {
      const r = await api.post<ResultDTO>("/v1/projections/simulate", inputs, signal);
      return {
        weightedReturnPct: D(r.weightedReturnPct),
        years: r.years.map(toYear),
        final: toYear(r.final),
      };
    },
    enabled: inputs !== null,
    // Mismos inputs, mismo resultado: no hace falta volver a pedirlo.
    staleTime: Infinity,
  });

export async function saveScenario(input: {
  id?: string;
  name: string;
  inputs: ProjectionInputs;
}): Promise<{ id: string }> {
  const body = { name: input.name, inputs: input.inputs };
  if (input.id) {
    await api.put(`/v1/projections/scenarios/${input.id}`, body);
    return { id: input.id };
  }
  return api.post<{ id: string }>("/v1/projections/scenarios", body);
}

export const deleteScenario = ({ id }: { id: string }) =>
  api.delete(`/v1/projections/scenarios/${id}`);
