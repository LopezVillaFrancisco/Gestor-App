import { useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { ApiError } from "@/lib/api";

export { ApiError } from "@/lib/api";

/**
 * Mutación contra la API con el manejo común: toasts, errores por campo e invalidación.
 *
 * Después de cada escritura se invalida toda la caché (solo se vuelven a pedir las queries que
 * están en pantalla). Es una app de un solo usuario con pocas queries: una operación cambia la
 * cartera, el inicio, el asistente y las proyecciones a la vez, y mantener esa lista a mano por
 * mutación sería una fuente de bugs a cambio de ahorrar un par de requests.
 */
export function useApiMutation<I, T>(
  fn: (input: I) => Promise<T>,
  opts: {
    successMessage?: string | ((data: T) => string);
    onSuccess?: (data: T) => void;
  } = {},
) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: async (data) => {
      await qc.invalidateQueries();
      if (opts.successMessage) {
        toast.success(
          typeof opts.successMessage === "function"
            ? opts.successMessage(data)
            : opts.successMessage,
        );
      }
      opts.onSuccess?.(data);
    },
    onError: (e) => {
      // Los errores de campo se muestran en el formulario; el resto, como toast.
      if (!(e instanceof ApiError && e.fieldErrors && Object.keys(e.fieldErrors).length)) {
        toast.error(e.message || "Algo salió mal.");
      }
    },
  });
}
