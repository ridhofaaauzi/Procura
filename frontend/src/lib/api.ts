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
  // Pesan backend untuk 4xx sudah dapat ditindaklanjuti; hanya kasus yang tidak membawa pesan berguna yang diganti.
  if (res.status === 429) message = "Terlalu banyak permintaan, coba lagi sebentar.";
  if (res.status === 503) message = "Layanan sedang sibuk, coba lagi sebentar.";
  if (res.status >= 500 && res.status !== 503) message = "Terjadi kesalahan pada server. Coba lagi nanti.";
  return new ApiError(res.status, code, message, requestId);
}

// Menukar refresh token; permintaan paralel berbagi satu proses agar token tidak dirotasi ganda.
export function refreshSession(): Promise<boolean> {
  if (refreshing) return refreshing;
  const rt = sessionStorage.getItem(REFRESH_KEY);
  if (!rt) return Promise.resolve(false);
  refreshing = (async () => {
    try {
      const res = await request(
        new URL("/api/v1/auth/refresh", window.location.origin),
        { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ refresh_token: rt }) },
        {},
      );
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
  // Pembatalan dari TanStack Query (query key berubah atau komponen dilepas).
  signal?: AbortSignal;
  timeoutMs?: number;
}

export const DEFAULT_TIMEOUT_MS = 30_000;

// Satu pintu untuk fetch: menerapkan timeout, menghormati pembatalan pemanggil, dan menyeragamkan kegagalan jaringan.
async function request(url: URL, init: RequestInit, opts: RequestOptions): Promise<Response> {
  const timeout = AbortSignal.timeout(opts.timeoutMs ?? DEFAULT_TIMEOUT_MS);
  const signal = opts.signal ? AbortSignal.any([opts.signal, timeout]) : timeout;
  try {
    return await fetch(url, { ...init, signal });
  } catch (err) {
    if (opts.signal?.aborted) throw err; // dibatalkan pemanggil: biarkan TanStack Query menanganinya
    if (timeout.aborted) throw new ApiError(0, "timeout", "Server tidak merespons tepat waktu, coba lagi.");
    throw new ApiError(0, "network", "Tidak dapat terhubung ke server. Periksa koneksi Anda.");
  }
}

// Jalur tunggal permintaan terautentikasi: query, Bearer, refresh sesi satu kali saat 401, dan pemetaan error. Mengembalikan Response sukses.
export async function apiRaw(path: string, opts: RequestOptions = {}): Promise<Response> {
  const url = new URL("/api/v1" + path, window.location.origin);
  for (const [k, v] of Object.entries(opts.query ?? {})) {
    if (v !== undefined && v !== "") url.searchParams.set(k, String(v));
  }
  const send = () => {
    const headers: Record<string, string> = {};
    const isForm = typeof FormData !== "undefined" && opts.body instanceof FormData;
    if (opts.body !== undefined && !isForm) headers["Content-Type"] = "application/json";
    if (opts.auth !== false && accessToken) headers.Authorization = `Bearer ${accessToken}`;
    return request(
      url,
      {
        method: opts.method ?? (opts.body !== undefined ? "POST" : "GET"),
        headers,
        body: opts.body === undefined ? undefined : isForm ? (opts.body as FormData) : JSON.stringify(opts.body),
      },
      opts,
    );
  };

  let res = await send();
  if (res.status === 401 && opts.auth !== false) {
    if (hasStoredRefresh() && (await refreshSession())) res = await send();
    if (res.status === 401) onSessionLost?.();
  }
  if (!res.ok) throw await parseError(res);
  return res;
}

export async function api<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  const res = await apiRaw(path, opts);
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

// Nama berkas dari Content-Disposition; hanya karakter aman (server sudah membersihkannya, ini lapisan kedua).
export function filenameFrom(res: Response, fallback: string): string {
  const m = /filename="([^"]+)"/.exec(res.headers.get("Content-Disposition") ?? "");
  const name = m?.[1].replace(/[^A-Za-z0-9._-]/g, "_");
  return name || fallback;
}

// Mengunduh berkas dari endpoint terautentikasi (anchor biasa tidak bisa mengirim header Authorization).
export async function downloadFile(path: string, query: RequestOptions["query"], fallbackName: string): Promise<string> {
  const res = await apiRaw(path, { query, timeoutMs: 120_000 });
  const name = filenameFrom(res, fallbackName);
  const url = URL.createObjectURL(await res.blob());
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
  return name;
}
