/**
 * Variables públicas de Vite (se embeben en el bundle: acá nunca va nada secreto).
 * Se validan al arrancar para fallar con un mensaje claro y no con un error raro de red.
 */
function required(name: string, value: string | undefined): string {
  if (!value) throw new Error(`Falta la variable ${name} (ver frontend/.env.example)`);
  return value;
}

export const env = {
  supabaseUrl: required("VITE_SUPABASE_URL", import.meta.env.VITE_SUPABASE_URL),
  supabaseAnonKey: required("VITE_SUPABASE_ANON_KEY", import.meta.env.VITE_SUPABASE_ANON_KEY),
  /** Sin barra final. Vacío: misma origin (en local, el proxy de Vite). */
  apiUrl: (import.meta.env.VITE_API_URL ?? "").replace(/\/$/, ""),
};
