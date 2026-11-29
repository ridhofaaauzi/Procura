import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, ApiError, hasAccessToken, setSession, setSessionLostHandler } from "./api";

const session = (a: string, r: string) => ({ access_token: a, access_expires_at: "", refresh_token: r, organization_id: "o" });
const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

describe("api client", () => {
  beforeEach(() => {
    sessionStorage.clear();
    setSession(null);
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    setSessionLostHandler(null);
  });

  it("mengirim Bearer dan menyimpan refresh token hanya di sessionStorage", async () => {
    setSession(session("acc1", "ref1"));
    expect(sessionStorage.getItem("procura.refresh")).toBe("ref1");
    expect(localStorage.length).toBe(0);
    const f = vi.fn().mockResolvedValue(json(200, { ok: true }));
    vi.stubGlobal("fetch", f);
    await api("/me");
    expect((f.mock.calls[0][1].headers as Record<string, string>).Authorization).toBe("Bearer acc1");
  });

  it("refresh otomatis saat 401 lalu mengulang permintaan sekali", async () => {
    setSession(session("old", "ref1"));
    const f = vi
      .fn()
      .mockResolvedValueOnce(json(401, { error: { code: "unauthenticated", message: "x" } }))
      .mockResolvedValueOnce(json(200, session("new", "ref2")))
      .mockResolvedValueOnce(json(200, { v: 1 }));
    vi.stubGlobal("fetch", f);
    await expect(api("/me")).resolves.toEqual({ v: 1 });
    expect(f).toHaveBeenCalledTimes(3);
    expect((f.mock.calls[2][1].headers as Record<string, string>).Authorization).toBe("Bearer new");
    expect(sessionStorage.getItem("procura.refresh")).toBe("ref2");
  });

  it("permintaan paralel yang 401 hanya memicu satu refresh (token dirotasi sekali)", async () => {
    setSession(session("old", "ref1"));
    let refreshes = 0;
    const f = vi.fn(async (url: URL | string, init?: RequestInit) => {
      const u = String(url);
      if (u.endsWith("/auth/refresh")) {
        refreshes++;
        await new Promise((r) => setTimeout(r, 10));
        return json(200, session("new", "ref2"));
      }
      const auth = (init?.headers as Record<string, string>).Authorization;
      return auth === "Bearer new" ? json(200, { ok: 1 }) : json(401, { error: { code: "unauthenticated", message: "x" } });
    });
    vi.stubGlobal("fetch", f);
    await Promise.all([api("/a"), api("/b"), api("/c")]);
    expect(refreshes).toBe(1);
  });

  it("sesi dianggap hilang bila refresh ditolak", async () => {
    setSession(session("old", "ref1"));
    const lost = vi.fn();
    setSessionLostHandler(lost);
    const f = vi.fn(async (url: URL | string) =>
      String(url).endsWith("/auth/refresh") ? json(401, { error: { code: "unauthenticated", message: "x" } }) : json(401, { error: { code: "unauthenticated", message: "x" } }),
    );
    vi.stubGlobal("fetch", f);
    await expect(api("/me")).rejects.toBeInstanceOf(ApiError);
    expect(lost).toHaveBeenCalled();
    expect(sessionStorage.getItem("procura.refresh")).toBeNull();
    expect(hasAccessToken()).toBe(false);
  });

  it("memetakan error terstandar dan 429", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(json(422, { error: { code: "invalid_input", message: "judul wajib", request_id: "r1" } })));
    await expect(api("/x", { auth: false, body: {} })).rejects.toMatchObject({ status: 422, code: "invalid_input", message: "judul wajib", requestId: "r1" });
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("", { status: 429 })));
    await expect(api("/x", { auth: false })).rejects.toMatchObject({ status: 429 });
  });

  it("kegagalan jaringan menjadi ApiError status 0 tanpa detail internal", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("Failed to fetch")));
    await expect(api("/x", { auth: false })).rejects.toMatchObject({ status: 0, code: "network" });
  });

  it("timeout membatalkan request dan dilaporkan sebagai timeout", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn((_u: unknown, init: RequestInit) => new Promise((_res, rej) => init.signal?.addEventListener("abort", () => rej(new DOMException("x", "TimeoutError"))))),
    );
    await expect(api("/x", { auth: false, timeoutMs: 20 })).rejects.toMatchObject({ status: 0, code: "timeout" });
  });

  it("pembatalan oleh pemanggil diteruskan apa adanya (bukan ApiError)", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn((_u: unknown, init: RequestInit) => new Promise((_res, rej) => init.signal?.addEventListener("abort", () => rej(new DOMException("x", "AbortError"))))),
    );
    const ctl = new AbortController();
    const p = api("/x", { auth: false, signal: ctl.signal });
    ctl.abort();
    await expect(p).rejects.not.toBeInstanceOf(ApiError);
  });

  it("5xx memakai pesan generik, 4xx memakai pesan backend", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(json(500, { error: { code: "internal_error", message: "pq: relation x does not exist" } })));
    await expect(api("/x", { auth: false })).rejects.toMatchObject({ status: 500, message: "Terjadi kesalahan pada server. Coba lagi nanti." });
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(json(409, { error: { code: "invalid_state", message: "status tidak mengizinkan" } })));
    await expect(api("/x", { auth: false })).rejects.toMatchObject({ status: 409, message: "status tidak mengizinkan" });
  });

  it("login dengan kredensial salah (401) tidak memicu refresh", async () => {
    const f = vi.fn().mockResolvedValue(json(401, { error: { code: "unauthenticated", message: "email atau password salah" } }));
    vi.stubGlobal("fetch", f);
    await expect(api("/auth/login", { auth: false, body: {} })).rejects.toMatchObject({ message: "email atau password salah" });
    expect(f).toHaveBeenCalledTimes(1);
  });
});
