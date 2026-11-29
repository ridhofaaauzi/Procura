import { describe, expect, it } from "vitest";
import { emptyItem, lineTotal, validDecimal, validateItems } from "./validation";
import { formatRupiah } from "@/lib/format";

describe("validasi item PR", () => {
  it("desimal mengikuti aturan backend", () => {
    expect(validDecimal("1", 3, false)).toBe(true);
    expect(validDecimal("1.234", 3, false)).toBe(true);
    expect(validDecimal("1.2345", 3, false)).toBe(false);
    expect(validDecimal("0", 3, false)).toBe(false);
    expect(validDecimal("0", 2, true)).toBe(true);
    expect(validDecimal("-1", 2, true)).toBe(false);
    expect(validDecimal("1e3", 2, true)).toBe(false);
    expect(validDecimal("", 2, true)).toBe(false);
    expect(validDecimal("1,5", 2, true)).toBe(false);
  });

  it("melaporkan kesalahan per item", () => {
    const ok = { ...emptyItem(), description: "Kertas A4", quantity: "2", unit_price: "1500.50" };
    const errs = validateItems([ok, { ...ok, description: " " }, { ...ok, quantity: "0" }, { ...ok, unit: "" }]);
    expect(errs[0]).toBe("");
    expect(errs[1]).toMatch(/Deskripsi/);
    expect(errs[2]).toMatch(/Kuantitas/);
    expect(errs[3]).toMatch(/Satuan/);
  });

  it("jumlah baris dibulatkan 2 desimal", () => {
    expect(lineTotal({ ...emptyItem(), quantity: "3", unit_price: "10.10" })).toBe(30.3);
    expect(lineTotal({ ...emptyItem(), quantity: "abc" })).toBe(0);
  });

  it("format Rupiah menangani nilai kosong", () => {
    expect(formatRupiah(null)).toBe("-");
    expect(formatRupiah("1500000")).toContain("1.500.000");
  });
});
