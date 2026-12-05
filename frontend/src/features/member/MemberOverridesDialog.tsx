import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { ErrorState, ListSkeleton, errorMessage } from "@/components/common";
import { OptionSelect } from "@/components/OptionSelect";
import { PlanUpgradeNotice } from "@/features/billing/PlanUpgradeNotice";
import { useEntitlements } from "@/features/billing/queries";
import { useAuth } from "@/providers/auth";
import type { Member } from "@/lib/types";
import { useMemberPermissions, usePermissionCatalog, useRemoveMemberOverride, useSetMemberOverride } from "./queries";

const OWNER = "owner";
type Mode = "default" | "grant" | "deny";

interface Props {
  member: Member;
  canManage: boolean;
  onClose: () => void;
}

export function MemberOverridesDialog({ member, canManage, onClose }: Props) {
  const { can } = useAuth();
  const catalog = usePermissionCatalog(true);
  const detail = useMemberPermissions(member.membership_id, true);
  const entitlements = useEntitlements();
  const setOverride = useSetMemberOverride(member.membership_id);
  const removeOverride = useRemoveMemberOverride(member.membership_id);

  const isOwner = member.role === OWNER;
  const canCustomRBAC = entitlements.data?.features ? Boolean(entitlements.data.features.custom_rbac) : true;
  const editable = canManage && !isOwner && canCustomRBAC;
  const busy = setOverride.isPending || removeOverride.isPending;

  const effectiveSet = new Set(detail.data?.effective ?? []);
  const overrideMap = new Map((detail.data?.overrides ?? []).map((o) => [o.permission, o.effect]));

  async function onChangeMode(code: string, next: Mode) {
    const current: Mode = overrideMap.get(code) ?? "default";
    if (next === current) return;
    try {
      if (next === "default") {
        await removeOverride.mutateAsync(code);
        toast.success(`Override ${code} dihapus`);
      } else {
        await setOverride.mutateAsync({ permission: code, effect: next });
        toast.success(`Override ${code} diatur ke ${next}`);
      }
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>Permission — {member.full_name}</DialogTitle>
          <DialogDescription>
            Role: <span className="font-medium text-foreground">{member.role}</span> · Aturan: efektif = (role ∪ grant) − deny (deny menang).
            {isOwner && " Owner selalu memiliki seluruh permission dan tidak dapat di-override."}
          </DialogDescription>
        </DialogHeader>
        {!isOwner && !canCustomRBAC && (
          <PlanUpgradeNotice
            title="Override permission anggota terkunci"
            description="Paket Starter tidak mendukung grant/deny per anggota. Upgrade ke Growth untuk mengaktifkan RBAC kustom."
          />
        )}
        {catalog.isPending || detail.isPending ? (
          <ListSkeleton rows={5} />
        ) : catalog.isError ? (
          <ErrorState error={catalog.error} onRetry={() => catalog.refetch()} />
        ) : detail.isError ? (
          <ErrorState error={detail.error} onRetry={() => detail.refetch()} />
        ) : (
          <div className="max-h-[60vh] divide-y overflow-y-auto pr-1 text-sm">
            {catalog.data.map((perm) => {
              const mode: Mode = overrideMap.get(perm.code) ?? "default";
              const effective = effectiveSet.has(perm.code);
              // Anti-eskalasi: hanya boleh memberi grant untuk permission yang dimiliki pemanggil.
              const options = [
                { value: "default", label: "Bawaan role" },
                ...(can(perm.code) || mode === "grant" ? [{ value: "grant", label: "Grant (izinkan)" }] : []),
                { value: "deny", label: "Deny (tolak)" },
              ];
              return (
                <div key={perm.code} className="flex flex-wrap items-center justify-between gap-3 py-2.5">
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-2">
                      <code className="text-xs font-semibold">{perm.code}</code>
                      <Badge variant={effective ? "default" : "secondary"}>{effective ? "Aktif" : "Nonaktif"}</Badge>
                    </div>
                    <p className="mt-0.5 text-xs text-muted-foreground">{perm.description}</p>
                  </div>
                  {editable ? (
                    <OptionSelect
                      ariaLabel={`Override ${perm.code}`}
                      className="w-44"
                      value={mode}
                      onChange={(v) => void onChangeMode(perm.code, v as Mode)}
                      options={options}
                      disabled={busy}
                    />
                  ) : (
                    <span className="text-xs text-muted-foreground">
                      {mode === "default" ? "Bawaan role" : mode === "grant" ? "Grant" : "Deny"}
                    </span>
                  )}
                </div>
              );
            })}
          </div>
        )}
        <DialogFooter>
          <Button type="button" variant="outline" onClick={onClose}>
            Tutup
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
