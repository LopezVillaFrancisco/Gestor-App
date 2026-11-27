import { useSuspenseQuery } from "@tanstack/react-query";
import { portfolioQuery } from "./api";

/** Cartera valuada. La ruta la precarga en el loader, así que nunca suspende al navegar. */
export function usePortfolio() {
  return useSuspenseQuery(portfolioQuery);
}
