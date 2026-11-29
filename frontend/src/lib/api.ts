import type { Session } from "./types";

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    public requestId?: string,
  ) {
    super(message);
  }
}

const REFRESH_KEY = "procura.refresh";

// Access token hanya di memori (hilang saat reload dan dipulihkan lewat refresh);
// refresh token di sessionStorage (per tab, hilang saat tab ditutup).
let accessToken: string | null = null;
let onSessionLost: (() => void) | null = null;
let refreshing: Promise<boolean> | null = null;

export function setSession(s: Session | null) {
  accessToken = s?.access_token ?? null;
  if (s) sessionStorage.setItem(REFRESH_KEY, s.refresh_token);
  else sessionStorage.removeItem(REFRESH_KEY);
}

export function hasStoredRefresh(): boolean {
  return sessionStorage.getItem(REFRESH_KEY) !== null;
}

export function hasAccessToken(): boolean {
  return accessToken !== null;
}

export function setSessionLostHandler(fn: (() => void) | null) {
  onSessionLost = fn;
}

async function parseError(res: Response): Promise<ApiError> {
  let code = "http_error";
  let message = `Permintaan gagal (${res.status})`;
  let requestId: string | undefined;
  try {
    const body = await res.json();
    if (body?.error) {
      code = body.error.code ?? code;
      message = body.error.message ?? message;
      requestId = body.error.request_id;
    }
  } catch {
    // body bukan JSON
  }
  if (res.status === 429) message = "Terlalu banyak permintaan, coba lagi sebentar.";
  if (res.status === 503 && code === "timeout") message = "Server sibuk, coba lagi.";
  return new ApiError(res.status, code, message, requestId);
}

// Menukar refresh token; permintaan paralel berbagi satu proses agar token tidak dirotasi ganda.
export function refreshSession(): Promise<boolean> {
  if (refreshing) return refreshing;
  const rt = sessionStorage.getItem(REFRESH_KEY);
  if (!rt) return Promise.resolve(false);
  refreshing = (async () => {
    try {
      const res = await fetch("/api/v1/auth/refresh", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ refresh_token: rt }),
      });
      if (!res.ok) {
        if (res.status === 401) setSession(null);
        return false;
      }
      setSession((await res.json()) as Session);
      return true;
    } catch {
      return false; // jaringan: sesi tidak dihapus, coba lagi nanti
    } finally {
      refreshing = null;
    }
  })();
  return refreshing;
}

export interface RequestOptions {
  method?: string;
  body?: unknown;
  query?: Record<string, string | number | boolean | undefined>;
  auth?: boolean;
}

export async function api<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  const url = new URL("/api/v1" + path, window.location.origin);
  for (const [k, v] of Object.entries(opts.query ?? {})) {
    if (v !== undefined && v !== "") url.searchParams.set(k, String(v));
  }
  const send = () => {
    const headers: Record<string, string> = {};
    if (opts.body !== undefined) headers["Content-Type"] = "application/json";
    if (opts.auth !== false && accessToken) headers.Authorization = `Bearer ${accessToken}`;
    return fetch(url, {
      method: opts.method ?? (opts.body !== undefined ? "POST" : "GET"),
      headers,
      body: opts.body !== undefined ? JSON.stringify(opts.body) : undefined,
    });
  };

  let res = await send();
  if (res.status === 401 && opts.auth !== false) {
    if (hasStoredRefresh() && (await refreshSession())) res = await send();
    if (res.status === 401) onSessionLost?.();
  }
  if (!res.ok) throw await parseError(res);
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}
