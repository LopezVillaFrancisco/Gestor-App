import { queryOptions } from "@tanstack/react-query";
import { api } from "@/lib/api";

export type EmergencyDTO = {
  settings: { targetMonths: number; location: string; prioritize: boolean; priorityPct: string };
  status: {
    targetUsd: string;
    balanceUsd: string;
    balanceArs: string | null;
    remainingUsd: string;
    progressPct: string;
    monthsCovered: string;
    complete: boolean;
    hasBaseline: boolean;
  };
  avgMonthlyExpenseUsd: string;
  avgMonths: string[];
  /** Aporte mensual sugerido al colchón según la regla de reparto del mes (USD). */
  monthlyContributionUsd: string;
  monthsToComplete: number | null;
  mep: string | null;
  history: {
    id: string;
    date: string;
    amount: string;
    currency: "ARS" | "USD";
    amountUsd: string;
    note: string | null;
  }[];
};

export const emergencyQuery = queryOptions({
  queryKey: ["emergency"],
  queryFn: ({ signal }) => api.get<EmergencyDTO>("/v1/emergency", undefined, signal),
});

/** targetMonths llega como texto del input; la API espera un entero (vacío → 0 → "Mínimo 1 mes"). */
export const saveEmergencySettings = (
  input: Omit<EmergencyDTO["settings"], "targetMonths"> & { targetMonths: number | string },
) => api.put("/v1/emergency/settings", { ...input, targetMonths: Number(input.targetMonths) || 0 });

export const addBalance = (input: {
  date: string;
  amount: string;
  currency: "ARS" | "USD";
  note?: string;
  fxRate?: string;
}) => api.post<{ id: string }>("/v1/emergency/balances", input);

export const deleteBalance = ({ id }: { id: string }) => api.delete(`/v1/emergency/balances/${id}`);
