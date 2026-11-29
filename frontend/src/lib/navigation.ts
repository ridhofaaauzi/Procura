import { Bell, ClipboardCheck, FileText, type LucideIcon } from "lucide-react";
import { ACCESS, type Permission } from "./permissions";

export interface NavItem {
  to: string;
  label: string;
  icon: LucideIcon;
  // salah satu permission ini cukup; kosong = semua pengguna
  access: readonly Permission[];
}

// Sumber tunggal menu: sidebar dan menu mobile memakai daftar ini, dan App.tsx memakai `access` yang sama untuk rute.
export const NAV_ITEMS: readonly NavItem[] = [
  { to: "/purchase-requests", label: "Purchase Request", icon: FileText, access: ACCESS.prList },
  { to: "/approvals", label: "Approval Inbox", icon: ClipboardCheck, access: ACCESS.approve },
  { to: "/notifications", label: "Notifikasi", icon: Bell, access: [] },
];
