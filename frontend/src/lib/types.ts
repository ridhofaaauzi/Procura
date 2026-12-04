// Tipe inti lintas-domain (autentikasi & pagination).
// Tipe spesifik domain diletakkan di masing-masing `features/<domain>/types.ts` dan diekspor ulang di sini untuk kompatibilitas.

export interface Session {
  access_token: string;
  access_expires_at: string;
  refresh_token: string;
  organization_id: string;
}

export interface Membership {
  membership_id: string;
  organization_id: string;
  organization_name: string;
  role: string;
}

export interface Me {
  id: string;
  email: string;
  full_name: string;
  active_organization_id: string;
  memberships: Membership[];
}

export interface Page<T> {
  items: T[];
  next_cursor?: string;
}

export type * from "@/features/approval/types";
export type * from "@/features/attachment/types";
export type * from "@/features/audit/types";
export type * from "@/features/billing/types";
export type * from "@/features/budget/types";
export type * from "@/features/department/types";
export type * from "@/features/member/types";
export type * from "@/features/notification/types";
export type * from "@/features/po/types";
export type * from "@/features/pr/types";
export type * from "@/features/quotation/types";
export type * from "@/features/vendor/types";
export type * from "@/features/workflow/types";
