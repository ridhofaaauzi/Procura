// Kode permission sama dengan backend (migration 00003 dan seterusnya). Satu tempat agar sidebar, rute, dan tombol
// aksi tidak menyimpan string sendiri-sendiri. Ini hanya untuk tampilan; backend menegakkan akses sebenarnya.
export const PERM = {
  PR_READ: "pr.read",
  PR_READ_ALL: "pr.read_all",
  PR_CREATE: "pr.create",
  PR_APPROVE: "pr.approve",
  DEPARTMENT_READ: "department.read",
  DEPARTMENT_MANAGE: "department.manage",
  BUDGET_READ: "budget.read",
  BUDGET_MANAGE: "budget.manage",
  WORKFLOW_MANAGE: "workflow.manage",
  MEMBER_READ: "member.read",
  MEMBER_MANAGE: "member.manage",
  MEMBER_INVITE: "member.invite",
  ROLE_MANAGE: "role.manage",
  ORG_MANAGE: "org.manage",
  AUDIT_READ: "audit.read",
  VENDOR_READ: "vendor.read",
  VENDOR_MANAGE: "vendor.manage",
  QUOTATION_READ: "quotation.read",
  QUOTATION_MANAGE: "quotation.manage",
  PO_READ: "po.read",
  PO_MANAGE: "po.manage",
} as const;

export type Permission = (typeof PERM)[keyof typeof PERM];

// Grup "salah satu dari": mis. melihat daftar PR cukup dengan pr.read, pr.read_all, atau pr.create.
export const ACCESS = {
  prList: [PERM.PR_READ, PERM.PR_READ_ALL, PERM.PR_CREATE],
  prCreate: [PERM.PR_CREATE],
  approve: [PERM.PR_APPROVE],
  departmentRead: [PERM.DEPARTMENT_READ, PERM.DEPARTMENT_MANAGE],
  budgetRead: [PERM.BUDGET_READ, PERM.BUDGET_MANAGE],
  workflowManage: [PERM.WORKFLOW_MANAGE],
  memberRead: [PERM.MEMBER_READ, PERM.MEMBER_MANAGE],
  roleManage: [PERM.ROLE_MANAGE],
  orgManage: [PERM.ORG_MANAGE],
  auditRead: [PERM.AUDIT_READ],
  vendorRead: [PERM.VENDOR_READ, PERM.VENDOR_MANAGE],
  poRead: [PERM.PO_READ, PERM.PO_MANAGE],
  quotationRead: [PERM.QUOTATION_READ, PERM.QUOTATION_MANAGE],
} as const satisfies Record<string, readonly Permission[]>;

// Daftar kosong berarti terbuka untuk semua pengguna yang sudah login.
export function canAny(can: (p: string) => boolean, any: readonly Permission[]): boolean {
  return any.length === 0 || any.some(can);
}
