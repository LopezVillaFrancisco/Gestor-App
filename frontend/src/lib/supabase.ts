import { createClient } from "@supabase/supabase-js";
import { env } from "./env";

/**
 * Supabase se usa solo para Auth: los datos nunca se leen por la Data API, siempre por la API de Go.
 * La sesión queda en localStorage y supabase-js renueva el access token antes de que venza.
 */
export const supabase = createClient(env.supabaseUrl, env.supabaseAnonKey, {
  auth: { persistSession: true, autoRefreshToken: true, detectSessionInUrl: false },
});

export async function accessToken(): Promise<string | null> {
  const { data } = await supabase.auth.getSession();
  return data.session?.access_token ?? null;
}
