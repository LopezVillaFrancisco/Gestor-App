import { z } from "zod";

const num = (min: number, max: number, label: string) =>
  z.coerce
    .number({ error: `${label}: ingresá un número` })
    .min(min, `${label}: mínimo ${min}`)
    .max(max, `${label}: máximo ${max}`);

/** Inputs de la calculadora (se guardan como JSON en ProjectionScenario). */
export const projectionInputsSchema = z.object({
  initialUsd: num(0, 1e9, "Capital inicial"),
  monthlyContributionUsd: num(0, 1e7, "Aporte mensual"),
  growthMode: z.enum(["pct", "fixed"]),
  growthValue: num(-100, 1e6, "Aumento anual"),
  capMonthlyUsd: num(0, 1e7, "Tope").nullable(),
  years: num(1, 60, "Años").int(),
  cryptoScenario: z.enum(["bear", "base", "bull"]),
  inflationPct: num(-5, 50, "Inflación"),
  withdrawalRatePct: num(0.5, 15, "Tasa de retiro"),
  assets: z
    .array(
      z.object({
        symbol: z.string().min(1).max(15),
        weightPct: num(0, 100, "Peso"),
        isCrypto: z.boolean(),
        expectedReturnPct: num(-50, 100, "Rendimiento"),
        scenarios: z
          .object({
            bear: num(-100, 300, "Bajista"),
            base: num(-100, 300, "Base"),
            bull: num(-100, 300, "Alcista"),
          })
          .optional(),
      }),
    )
    .min(1, "Agregá al menos un activo")
    .max(30),
});
export type ProjectionInputs = z.infer<typeof projectionInputsSchema>;

export const saveScenarioSchema = z.object({
  id: z.string().optional(),
  name: z.string().trim().min(1, "Poné un nombre").max(60),
  inputs: projectionInputsSchema,
});
