import { describe, expect, it } from "vitest";
import { DEFAULT_LANDING, safeRedirect } from "./redirect";
import { shouldRetry } from "./query";
import { sameSet } from "@/providers/auth";
import { ApiError } from "./api";

describe("safeRedirect", () => {
  it("menerima path internal beserta query", () => {
    expect(safeRedirect("/purchase-requests/abc?x=1")).toBe("/purchase-requests/abc?x=1");
    expect(safeRedirect("/approvals")).toBe("/approvals");
  });

  it.each([
    "//evil.com",
    "//evil.com/path",
    "/\\evil.com",
    "https://evil.com",
    "javascript:alert(1)",
    "evil.com",
    "/\t/evil.com",
    "/\n/evil.com",
    "",
    undefined,
    null,
    42,
    "/login",
    "/register?x=1",
  ])("menolak %j", (v) => {
    expect(safeRedirect(v)).toBe(DEFAULT_LANDING);
  });
});

describe("shouldRetry", () => {
  it("mengulang sekali hanya untuk jaringan, timeout, dan 5xx", () => {
    expect(shouldRetry(0, new ApiError(0, "network", "x"))).toBe(true);
    expect(shouldRetry(0, new ApiError(503, "timeout", "x"))).toBe(true);
    expect(shouldRetry(0, new ApiError(500, "internal_error", "x"))).toBe(true);
    expect(shouldRetry(1, new ApiError(500, "internal_error", "x"))).toBe(false);
    for (const s of [400, 401, 403, 404, 409, 422, 429]) expect(shouldRetry(0, new ApiError(s, "c", "x"))).toBe(false);
    expect(shouldRetry(0, new Error("bug render"))).toBe(false);
  });
});

describe("sameSet", () => {
  it("membandingkan isi tanpa peduli urutan", () => {
    expect(sameSet(new Set(["a", "b"]), ["b", "a"])).toBe(true);
    expect(sameSet(new Set(["a"]), ["a", "b"])).toBe(false);
    expect(sameSet(new Set(["a", "b"]), ["a", "c"])).toBe(false);
  });
});
