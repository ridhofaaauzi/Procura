import { Bell, Building2, ClipboardCheck, CreditCard, FileText, GitBranch, LayoutDashboard, PackageCheck, ScrollText, Shield, ShoppingCart, Store, Users, Wallet, type LucideIcon } from "lucide-react";
import { ACCESS, type Permission } from "./permissions";

export interface NavItem {
  to: string;
  label: string;
  icon: LucideIcon;
  // salah satu permission ini cukup; kosong = semua pengguna
  access: readonly Permission[];
  // judul kelompok di sidebar; tanpa group = kelompok utama
  group?: string;
}

// Sumber tunggal menu: sidebar dan menu mobile memakai daftar ini, dan App.tsx memakai `access` yang sama untuk rute.
export const NAV_ITEMS: readonly NavItem[] = [
  { to: "/dashboard", label: "Dashboard", icon: LayoutDashboard, access: [] },
  { to: "/purchase-requests", label: "Purchase Request", icon: FileText, access: ACCESS.prList },
  { to: "/approvals", label: "Approval Inbox", icon: ClipboardCheck, access: ACCESS.approve },
  { to: "/notifications", label: "Notifikasi", icon: Bell, access: [] },
  { to: "/vendors", label: "Vendor", icon: Store, access: ACCESS.vendorRead, group: "Pengadaan" },
  { to: "/purchase-orders", label: "Purchase Order", icon: ShoppingCart, access: ACCESS.poRead, group: "Pengadaan" },
  { to: "/goods-receipts", label: "Penerimaan Barang", icon: PackageCheck, access: ACCESS.poRead, group: "Pengadaan" },
  { to: "/departments", label: "Departemen", icon: Building2, access: ACCESS.departmentRead, group: "Administrasi" },
  { to: "/budgets", label: "Budget", icon: Wallet, access: ACCESS.budgetRead, group: "Administrasi" },
  { to: "/workflows", label: "Workflow approval", icon: GitBranch, access: ACCESS.workflowManage, group: "Administrasi" },
  { to: "/members", label: "Anggota", icon: Users, access: ACCESS.memberRead, group: "Administrasi" },
  { to: "/roles", label: "Role & Permission", icon: Shield, access: ACCESS.roleManage, group: "Administrasi" },
  { to: "/billing", label: "Langganan", icon: CreditCard, access: ACCESS.orgManage, group: "Administrasi" },
  { to: "/audit-logs", label: "Audit Log", icon: ScrollText, access: ACCESS.auditRead, group: "Administrasi" },
];

// Mengelompokkan menu berdasarkan `group` dengan mempertahankan urutan kemunculan; tanpa group = "" (utama).
export function groupNav(items: readonly NavItem[]): [string, NavItem[]][] {
  const groups = new Map<string, NavItem[]>();
  for (const item of items) {
    const key = item.group ?? "";
    const bucket = groups.get(key);
    if (bucket) bucket.push(item);
    else groups.set(key, [item]);
  }
  return [...groups];
}
