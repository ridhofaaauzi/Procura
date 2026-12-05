import { describe, expect, it } from "vitest";
import { NAV_ITEMS, groupNav } from "./navigation";
import { validAmount } from "@/features/budget/queries";

describe("groupNav", () => {
  it("mengelompokkan menu dan mempertahankan urutan kemunculan", () => {
    const groups = groupNav(NAV_ITEMS);
    expect(groups.map(([g]) => g)).toEqual(["", "Pengadaan", "Administrasi"]);
    expect(groups[0][1][0].to).toBe("/dashboard"); // beranda: terbuka untuk semua pengguna
    expect(groups[1][1].map((i) => i.to)).toEqual(["/vendors", "/purchase-orders", "/goods-receipts"]);
    expect(groups[2][1].map((i) => i.to)).toEqual(["/departments", "/budgets", "/workflows", "/members", "/roles", "/billing", "/audit-logs"]);
  });

  it("kelompok kosong bila tidak ada item (menu Administrasi hilang tanpa permission)", () => {
    expect(groupNav([])).toEqual([]);
    expect(groupNav(NAV_ITEMS.filter((i) => !i.group)).map(([g]) => g)).toEqual([""]);
  });

  it("setiap rute menu unik", () => {
    const to = NAV_ITEMS.map((i) => i.to);
    expect(new Set(to).size).toBe(to.length);
  });
});

describe("validAmount", () => {
  it.each(["1", "1500000", "1500000.5", "0.01", " 25.00 "])("menerima %j", (v) => expect(validAmount(v)).toBe(true));
  it.each(["", "0", "0.00", "-5", "1.234", "1e6", "1,5", "abc", "1.", ".5"])("menolak %j", (v) => expect(validAmount(v)).toBe(false));
});
