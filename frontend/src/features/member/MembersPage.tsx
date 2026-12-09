import { useState } from "react";
import { Shield, UserPlus } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EmptyState, ErrorState, FieldError, PageHeader, StatusBadge, TableSkeleton, errorMessage } from "@/components/common";
import { FormDialog } from "@/components/FormDialog";
import { OptionSelect } from "@/components/OptionSelect";
import { PlanUpgradeNotice } from "@/features/billing/PlanUpgradeNotice";
import { useEntitlements } from "@/features/billing/queries";
import { useAuth } from "@/providers/auth";
import { formatDateTime } from "@/lib/format";
import { PERM } from "@/lib/permissions";
import type { Member, Role } from "@/lib/types";
import { MemberOverridesDialog } from "./MemberOverridesDialog";
import { useChangeRole, useInvitations, useInvite, useMembers, useRevokeInvitation, useRoles } from "./queries";

const OWNER = "owner";
const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

const roleOptions = (roles: readonly Role[]) => roles.map((r) => ({ value: r.code, label: r.name }));
const roleName = (roles: readonly Role[] | undefined, code: string) => roles?.find((r) => r.code === code)?.name ?? code;

export function MembersPage() {
  const { can, activeMembership } = useAuth();
  const members = useMembers();
  const entitlements = useEntitlements();
  const canManage = can(PERM.MEMBER_MANAGE);
  const canInvite = can(PERM.MEMBER_INVITE);
  const roles = useRoles(canManage || canInvite);
  const invitations = useInvitations(canInvite);
  const revokeInvite = useRevokeInvitation();
  const changeRole = useChangeRole();
  const [inviting, setInviting] = useState(false);
  const [inspecting, setInspecting] = useState<Member | null>(null);

  const rows = members.data ?? [];
  // Owner tidak dapat diubah dan tidak boleh menjadi pilihan; pilihan lain mengikuti role organisasi.
  const assignable = (roles.data ?? []).filter((r) => r.code !== OWNER);
  const myMembership = activeMembership?.membership_id;

  const usage = entitlements.data?.usage;
  const usedSeats = usage ? usage.active_members + usage.pending_invitations : 0;
  const maxSeats = usage?.max_active_members ?? null;
  const seatFull = maxSeats !== null && usedSeats >= maxSeats;

  return (
    <div>
      <PageHeader
        title="Anggota"
        description={
          usage
            ? `Pengguna yang tergabung di organisasi ini · Kuota kursi: ${usedSeats} / ${maxSeats ?? "∞"} (${usage.active_members} aktif${usage.pending_invitations > 0 ? `, ${usage.pending_invitations} undangan menunggu` : ""}).`
            : "Pengguna yang tergabung di organisasi ini beserta role-nya."
        }
        actions={
          can(PERM.MEMBER_INVITE) && (
            <Button disabled={seatFull} onClick={() => setInviting(true)}>
              <UserPlus className="size-4" /> Undang anggota
            </Button>
          )
        }
      />
      {seatFull && (
        <div className="mb-4">
          <PlanUpgradeNotice
            title="Kuota anggota paket telah penuh"
            description={`Organisasi Anda telah menggunakan ${usedSeats} dari ${maxSeats} kursi pada paket ${entitlements.data?.plan_name ?? "Starter"}. Upgrade paket untuk mengundang anggota baru.`}
          />
        </div>
      )}
      {changeRole.isError && (
        <p role="alert" className="mb-4 rounded-md border border-destructive/40 bg-destructive/10 p-3 text-sm text-destructive">
          {errorMessage(changeRole.error)}
        </p>
      )}
      {members.isPending ? (
        <TableSkeleton rows={5} cols={5} />
      ) : members.isError ? (
        <ErrorState error={members.error} onRetry={() => members.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState title="Belum ada anggota" />
      ) : (
        <div className="rounded-lg border bg-background">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Nama</TableHead>
                <TableHead>Email</TableHead>
                <TableHead>Role</TableHead>
                <TableHead>Status</TableHead>
                <TableHead className="w-1" />
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((m) => {
                const editable = canManage && m.role !== OWNER && m.membership_id !== myMembership && m.status === "active" && assignable.length > 0;
                return (
                  <TableRow key={m.membership_id}>
                    <TableCell className="font-medium">{m.full_name}</TableCell>
                    <TableCell className="text-muted-foreground">{m.email}</TableCell>
                    <TableCell>
                      {editable ? (
                        <OptionSelect
                          ariaLabel={`Role ${m.full_name}`}
                          className="w-44"
                          value={m.role}
                          onChange={(role) =>
                            role !== m.role && changeRole.mutate({ membershipId: m.membership_id, role }, { onSuccess: () => toast.success("Role diubah") })
                          }
                          options={roleOptions(assignable)}
                          disabled={changeRole.isPending}
                        />
                      ) : (
                        roleName(roles.data, m.role)
                      )}
                    </TableCell>
                    <TableCell>
                      <StatusBadge status={m.status === "active" ? "approved" : "cancelled"} label={m.status === "active" ? "Aktif" : m.status} />
                    </TableCell>
                    <TableCell className="whitespace-nowrap">
                      <Button size="sm" variant="outline" onClick={() => setInspecting(m)}>
                        <Shield className="size-3.5" /> Permission
                      </Button>
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        </div>
      )}
      {canInvite && (invitations.data?.items.length ?? 0) > 0 && (
        <div className="mt-6 space-y-2">
          <h2 className="text-sm font-semibold text-foreground">Undangan Menunggu ({invitations.data?.items.length})</h2>
          <div className="rounded-lg border bg-background">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Email</TableHead>
                  <TableHead>Role</TableHead>
                  <TableHead>Berlaku Hingga</TableHead>
                  <TableHead className="w-1" />
                </TableRow>
              </TableHeader>
              <TableBody>
                {invitations.data?.items.map((inv) => (
                  <TableRow key={inv.id}>
                    <TableCell className="font-medium">{inv.email}</TableCell>
                    <TableCell>{inv.role_name}</TableCell>
                    <TableCell className="text-xs text-muted-foreground">{formatDateTime(inv.expires_at)}</TableCell>
                    <TableCell className="text-right">
                      <Button
                        size="sm"
                        variant="outline"
                        disabled={revokeInvite.isPending}
                        onClick={() =>
                          revokeInvite.mutate(inv.id, {
                            onSuccess: () => toast.success(`Undangan untuk ${inv.email} dibatalkan`),
                            onError: (err) => toast.error(errorMessage(err)),
                          })
                        }
                      >
                        Batalkan
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        </div>
      )}

      {inviting && <InviteDialog roles={assignable} onClose={() => setInviting(false)} />}
      {inspecting && <MemberOverridesDialog member={inspecting} canManage={canManage && inspecting.membership_id !== myMembership} onClose={() => setInspecting(null)} />}
    </div>
  );
}

function InviteDialog({ roles, onClose }: { roles: readonly Role[]; onClose: () => void }) {
  const invite = useInvite();
  const [email, setEmail] = useState("");
  const [role, setRole] = useState("");
  const [touched, setTouched] = useState(false);
  const emailOk = EMAIL_RE.test(email.trim());

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title="Undang anggota"
      description="Tautan undangan dikirim ke email penerima. Token tidak ditampilkan di sini."
      submitLabel="Kirim undangan"
      canSubmit={emailOk && role !== ""}
      onSubmit={async () => {
        const inv = await invite.mutateAsync({ email: email.trim(), role });
        // Hanya mode development tanpa SMTP yang mengembalikan token; produksi mengirimnya lewat email.
        toast.success(inv.token ? "Undangan dibuat (mode development: token dikembalikan API)" : "Undangan dikirim ke email penerima");
      }}
    >
      <div className="space-y-2">
        <Label htmlFor="inv-email">Email</Label>
        <Input
          id="inv-email"
          type="email"
          value={email}
          onChange={(e) => {
            setEmail(e.target.value);
            setTouched(true);
          }}
        />
        {touched && email !== "" && !emailOk && <FieldError message="Format email tidak valid" />}
      </div>
      <div className="space-y-2">
        <Label htmlFor="inv-role">Role</Label>
        <OptionSelect id="inv-role" value={role} onChange={setRole} options={roleOptions(roles)} placeholder="Pilih role..." />
      </div>
    </FormDialog>
  );
}
