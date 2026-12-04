import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { adminApi, ApiError, getAdminToken, setAdminToken, setUnauthorizedHandler } from "./api";

describe("adminApi", () => {
  beforeEach(() => {
    setAdminToken("tok-1");
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    setAdminToken(null);
    setUnauthorizedHandler(null);
  });

  it("menormalkan error 500 agar tidak membocorkan detail internal server", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(JSON.stringify({ error: { code: "db_err", message: "pq: syntax error" } }), { status: 500 })),
    );

    await expect(adminApi("/overview")).rejects.toMatchObject({
      status: 500,
      message: "Terjadi kesalahan pada server. Coba lagi nanti.",
    });
  });

  it("menghapus token dan memanggil onUnauthorized saat menerima 401", async () => {
    const onUnauth = vi.fn();
    setUnauthorizedHandler(onUnauth);
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ error: { code: "unauthenticated", message: "expired" } }), { status: 401 })));

    await expect(adminApi("/overview")).rejects.toBeInstanceOf(ApiError);
    expect(getAdminToken()).toBeNull();
    expect(onUnauth).toHaveBeenCalledTimes(1);
  });
});
