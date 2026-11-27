import { queryOptions } from "@tanstack/react-query";
import type { BudgetDTO } from "@/features/budget/types";
import { portfolioQuery } from "@/features/investments/api";
import type { PortfolioDTO } from "@/features/investments/types";
import { api } from "@/lib/api";
import { queryClient } from "@/lib/query-client";

export type HomeData = {
  portfolio: PortfolioDTO;
  month: Pick<BudgetDTO, "month" | "summary" | "split">;
  emergency: {
    progressPct: string;
    balanceUsd: string;
    targetUsd: string;
    monthsCovered: string;
    targetMonths: number;
    complete: boolean;
    hasBaseline: boolean;
  };
};

export const homeQuery = queryOptions({
  queryKey: ["home"],
  queryFn: async ({ signal }) => {
    const data = await api.get<HomeData>("/v1/home", undefined, signal);
    // La cartera ya vino en la respuesta: se guarda en su propia query para que el inicio y
    // Inversiones compartan caché (y el refresco cada 5 min) sin pedirla dos veces.
    queryClient.setQueryData(portfolioQuery.queryKey, data.portfolio);
    return data;
  },
});
