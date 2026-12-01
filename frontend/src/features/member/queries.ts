import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { Member, Role } from "@/lib/types";

export const memberKeys = {
  all: ["members"] as const,
  list: () => [...memberKeys.all, "list"] as const,
  roles: () => [...memberKeys.all, "roles"] as const,
};

// Daftar anggota organisasi (butuh member.read). Dipakai untuk memilih manajer departemen dan approver.
export function useMembers(enabled = true) {
  return useQuery({
    queryKey: memberKeys.list(),
    queryFn: ({ signal }) => api<Member[]>("/members", { signal }),
    staleTime: 60_000,
    enabled,
  });
}

export function useRoles(enabled = true) {
  return useQuery({
    queryKey: memberKeys.roles(),
    queryFn: ({ signal }) => api<Role[]>("/roles", { signal }),
    staleTime: 5 * 60_000,
    enabled,
  });
}

export function useChangeRole() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ membershipId, role }: { membershipId: string; role: string }) =>
      api(`/members/${membershipId}/role`, { method: "PUT", body: { role } }),
    onSuccess: () => qc.invalidateQueries({ queryKey: memberKeys.all }),
  });
}

export interface Invitation {
  id: string;
  email: string;
  role: string;
  token?: string; // hanya terisi pada mode development tanpa SMTP
  expires_at: string;
}

export function useInvite() {
  return useMutation({
    mutationFn: (input: { email: string; role: string }) => api<Invitation>("/invitations", { body: input }),
  });
}

export function memberOptions(members: readonly Member[] | undefined) {
  return (members ?? [])
    .filter((m) => m.status === "active")
    .map((m) => ({ value: m.membership_id, label: `${m.full_name} (${m.email})` }));
}
