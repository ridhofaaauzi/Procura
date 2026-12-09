import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { Member, MemberPermissionsDetail, PermissionCatalogItem, Role } from "@/lib/types";

export const memberKeys = {
  all: ["members"] as const,
  list: () => [...memberKeys.all, "list"] as const,
  invitations: () => [...memberKeys.all, "invitations"] as const,
  roles: () => [...memberKeys.all, "roles"] as const,
  permissions: () => [...memberKeys.all, "permissions"] as const,
  memberPermissions: (membershipId: string) => [...memberKeys.all, "permissions", membershipId] as const,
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

export function usePermissionCatalog(enabled = true) {
  return useQuery({
    queryKey: memberKeys.permissions(),
    queryFn: ({ signal }) => api<PermissionCatalogItem[]>("/permissions", { signal }),
    staleTime: 10 * 60_000,
    enabled,
  });
}

export function useMemberPermissions(membershipId: string, enabled = true) {
  return useQuery({
    queryKey: memberKeys.memberPermissions(membershipId),
    queryFn: ({ signal }) => api<MemberPermissionsDetail>(`/members/${membershipId}/permissions`, { signal }),
    enabled: Boolean(membershipId) && enabled,
  });
}

export function useSetMemberOverride(membershipId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ permission, effect }: { permission: string; effect: "grant" | "deny" }) =>
      api<void>(`/members/${membershipId}/overrides/${encodeURIComponent(permission)}`, { method: "PUT", body: { effect } }),
    onSuccess: () => qc.invalidateQueries({ queryKey: memberKeys.memberPermissions(membershipId) }),
  });
}

export function useRemoveMemberOverride(membershipId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (permission: string) => api<void>(`/members/${membershipId}/overrides/${encodeURIComponent(permission)}`, { method: "DELETE" }),
    onSuccess: () => qc.invalidateQueries({ queryKey: memberKeys.memberPermissions(membershipId) }),
  });
}

export function useUpdateRolePermissions() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ roleId, permissions }: { roleId: string; permissions: string[] }) =>
      api<void>(`/roles/${roleId}/permissions`, { method: "PUT", body: { permissions } }),
    onSuccess: () => qc.invalidateQueries({ queryKey: memberKeys.all }),
  });
}

export function useCreateRole() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: { code: string; name: string; permissions: string[] }) =>
      api<Role>("/roles", { method: "POST", body: input }),
    onSuccess: () => qc.invalidateQueries({ queryKey: memberKeys.all }),
  });
}

export function useDeleteRole() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (roleId: string) => api<void>(`/roles/${roleId}`, { method: "DELETE" }),
    onSuccess: () => qc.invalidateQueries({ queryKey: memberKeys.all }),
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

export interface PendingInvitation {
  id: string;
  email: string;
  role_code: string;
  role_name: string;
  expires_at: string;
  created_at: string;
}

export function useInvitations(enabled = true) {
  return useQuery({
    queryKey: memberKeys.invitations(),
    queryFn: ({ signal }) => api<{ items: PendingInvitation[] }>("/invitations", { signal }),
    enabled,
  });
}

export function useInvite() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: { email: string; role: string }) => api<Invitation>("/invitations", { body: input }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: memberKeys.invitations() });
      void qc.invalidateQueries({ queryKey: ["billing"] });
    },
  });
}

export function useRevokeInvitation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api<void>(`/invitations/${id}`, { method: "DELETE" }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: memberKeys.invitations() });
      void qc.invalidateQueries({ queryKey: ["billing"] });
    },
  });
}

export function memberOptions(members: readonly Member[] | undefined) {
  return (members ?? [])
    .filter((m) => m.status === "active")
    .map((m) => ({ value: m.membership_id, label: `${m.full_name} (${m.email})` }));
}
