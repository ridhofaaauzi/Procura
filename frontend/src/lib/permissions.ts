// Kode permission sama dengan backend (migration 00003). Satu tempat agar sidebar, rute, dan tombol aksi
// tidak menyimpan string sendiri-sendiri. Ini hanya untuk tampilan; backend menegakkan akses sebenarnya.
export const PERM = {
  PR_READ: "pr.read",
  PR_READ_ALL: "pr.read_all",
  PR_CREATE: "pr.create",
  PR_APPROVE: "pr.approve",
} as const;

export type Permission = (typeof PERM)[keyof typeof PERM];

// Grup "salah satu dari": mis. melihat daftar PR cukup dengan pr.read, pr.read_all, atau pr.create.
export const ACCESS = {
  prList: [PERM.PR_READ, PERM.PR_READ_ALL, PERM.PR_CREATE],
  prCreate: [PERM.PR_CREATE],
  approve: [PERM.PR_APPROVE],
} as const satisfies Record<string, readonly Permission[]>;

// Daftar kosong berarti terbuka untuk semua pengguna yang sudah login.
export function canAny(can: (p: string) => boolean, any: readonly Permission[]): boolean {
  return any.length === 0 || any.some(can);
}
