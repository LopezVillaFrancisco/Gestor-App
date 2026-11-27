import { queryOptions } from "@tanstack/react-query";
import { api } from "@/lib/api";

export type SettingsDTO = {
  driftThresholdPts: string;
  avgMonthsWindow: number;
  riskProfile: string;
  horizon: string;
};

export const settingsQuery = queryOptions({
  queryKey: ["settings"],
  queryFn: ({ signal }) => api.get<SettingsDTO>("/v1/settings", undefined, signal),
});

/** PATCH: solo se mandan los campos que cambian. */
export const patchSettings = (input: Partial<SettingsDTO>) =>
  api.patch<SettingsDTO>("/v1/settings", input);

export const saveProfile = (input: { riskProfile: string; horizon: string }) =>
  patchSettings(input);
export const saveBudgetSettings = (input: { avgMonthsWindow: number | string }) =>
  patchSettings({ avgMonthsWindow: Number(input.avgMonthsWindow) || 0 });
export const saveInvestmentSettings = (input: { driftThresholdPts: string }) =>
  patchSettings(input);
