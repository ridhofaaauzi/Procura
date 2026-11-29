// Query key terstruktur: invalidasi bisa ditargetkan (mis. hanya daftar, atau hanya satu PR) tanpa
// membuang cache yang tidak berubah. Cache dikosongkan penuh saat login/logout (lihat lib/auth.tsx);
// jika nanti ada pergantian organisasi, kosongkan juga di sana.
export interface PRListFilter {
  status: string;
  q: string;
  mine: boolean;
}

export const prKeys = {
  all: ["pr"] as const,
  lists: () => [...prKeys.all, "list"] as const,
  list: (f: PRListFilter) => [...prKeys.lists(), f] as const,
  detail: (id: string) => [...prKeys.all, "detail", id] as const,
  timeline: (id: string) => [...prKeys.all, "timeline", id] as const,
  approvals: (id: string) => [...prKeys.all, "approvals", id] as const,
  departments: () => ["departments", "active"] as const,
};
