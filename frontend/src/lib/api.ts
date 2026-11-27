import { env } from "./env";
import { accessToken, supabase } from "./supabase";

/** Error de la API de Go: `{"error": {"code", "message", "fields"?, "requestId"}}`. */
export class ApiError extends Error {
  constructor(
    message: string,
    public readonly status: number,
    public readonly code: string,
    /** Errores por campo, con el mismo formato que usan los formularios. */
    public readonly fieldErrors?: Record<string, string[]>,
    public readonly requestId?: string,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

type ErrorBody = {
  error?: { code?: string; message?: string; fields?: Record<string, string>; requestId?: string };
};

type Query = Record<string, string | number | undefined | null>;

async function request<T>(
  method: string,
  path: string,
  opts: { body?: unknown; query?: Query; signal?: AbortSignal } = {},
): Promise<T> {
  const url = new URL(env.apiUrl + path, window.location.origin);
  for (const [k, v] of Object.entries(opts.query ?? {})) {
    if (v !== undefined && v !== null && v !== "") url.searchParams.set(k, String(v));
  }

  const headers: Record<string, string> = { Accept: "application/json" };
  const token = await accessToken();
  if (token) headers.Authorization = `Bearer ${token}`;
  if (opts.body !== undefined) headers["Content-Type"] = "application/json";

  let res: Response;
  try {
    res = await fetch(url, {
      method,
      headers,
      body: opts.body === undefined ? undefined : JSON.stringify(opts.body),
      signal: opts.signal,
    });
  } catch (e) {
    if (e instanceof DOMException && e.name === "AbortError") throw e;
    throw new ApiError("No pudimos conectar con el servidor. Revisá tu conexión.", 0, "NETWORK");
  }

  if (res.status === 204) return undefined as T;
  if (res.ok) return (await res.json()) as T;

  const body = (await res.json().catch(() => ({}))) as ErrorBody;
  const err = body.error ?? {};
  // Sesión vencida o revocada: se cierra acá y el router manda al login.
  if (res.status === 401) await supabase.auth.signOut({ scope: "local" });

  const fields = err.fields
    ? Object.fromEntries(Object.entries(err.fields).map(([k, v]) => [k, [v]]))
    : undefined;
  throw new ApiError(
    err.message ?? `Error ${res.status}`,
    res.status,
    err.code ?? "UNKNOWN",
    fields,
    err.requestId,
  );
}

export const api = {
  get: <T>(path: string, query?: Query, signal?: AbortSignal) =>
    request<T>("GET", path, { query, signal }),
  post: <T>(path: string, body?: unknown, signal?: AbortSignal) =>
    request<T>("POST", path, { body: body ?? {}, signal }),
  put: <T>(path: string, body: unknown) => request<T>("PUT", path, { body }),
  patch: <T>(path: string, body: unknown) => request<T>("PATCH", path, { body }),
  delete: <T = void>(path: string) => request<T>("DELETE", path),
};
