import { queryOptions } from "@tanstack/react-query";
import { api, ApiError } from "@/lib/api";
import { supabase } from "@/lib/supabase";

export type Me = { id: string; email: string };

export const meQuery = queryOptions({
  queryKey: ["me"],
  queryFn: ({ signal }) => api.get<Me>("/v1/me", undefined, signal),
  staleTime: Infinity,
});

const GENERIC = "Email o contraseña incorrectos.";

/**
 * Login con Supabase y verificación contra la API: aunque Supabase acepte la contraseña, si el
 * email no es el autorizado (ALLOWED_EMAIL en el servidor) la API responde 403 y se cierra la sesión.
 * Al usuario siempre se le muestra el mismo mensaje genérico.
 */
export async function signIn(email: string, password: string): Promise<string | null> {
  const { error } = await supabase.auth.signInWithPassword({ email, password });
  if (error) {
    if (error.status === 429) return "Demasiados intentos. Esperá unos minutos.";
    return GENERIC;
  }
  try {
    await api.get<Me>("/v1/me");
    return null;
  } catch (e) {
    await supabase.auth.signOut({ scope: "local" });
    if (e instanceof ApiError && (e.status === 401 || e.status === 403)) return GENERIC;
    return e instanceof Error ? e.message : GENERIC;
  }
}

export async function signOut() {
  await supabase.auth.signOut();
}
