import { QueryClient } from "@tanstack/react-query";
import { ApiError } from "./api";

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 60_000,
      refetchOnWindowFocus: true,
      // Un reintento ante fallas de red o 5xx; nunca ante errores del cliente (401, 404, 429…).
      retry: (count, error) =>
        count < 1 && !(error instanceof ApiError && error.status < 500 && error.status > 0),
    },
  },
});
