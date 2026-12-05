import { useState } from "react";
import { Shield } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { CardGridSkeleton, EmptyState, ErrorState, PageHeader } from "@/components/common";
import { FormDialog } from "@/components/FormDialog";
import { PlanUpgradeNotice } from "@/features/billing/PlanUpgradeNotice";
import { useEntitlements } from "@/features/billing/queries";
import { useAuth } from "@/providers/auth";
import { PERM } from "@/lib/permissions";
import type { PermissionCatalogItem, Role } from "@/lib/types";
import { usePermissionCatalog, useRoles, useUpdateRolePermissions } from "./queries";

const OWNER = "owner";

export function RolesPage() {
  const { can } = useAuth();
  const canManage = can(PERM.ROLE_MANAGE);
  const roles = useRoles(true);
  const catalog = usePermissionCatalog(true);
  const entitlements = useEntitlements();
  const [editing, setEditing] = useState<Role | null>(null);

  const canCustomRBAC = entitlements.data?.features ? Boolean(entitlements.data.features.custom_rbac) : true;
  const items = roles.data ?? [];

  return (
    <div>
      <PageHeader
        title="Role & Permission"
        description="Kelola daftar permission untuk setiap role organisasi. Role Owner selalu memiliki seluruh permission."
      />
      {!canCustomRBAC && (
        <div className="mb-5">
          <PlanUpgradeNotice
            title="Kustomisasi permission role terkunci"
            description="Paket Starter menggunakan template role standar. Upgrade ke Growth untuk mengubah permission per role."
          />
        </div>
      )}
      {roles.isPending || catalog.isPending ? (
        <CardGridSkeleton cards={4} />
      ) : roles.isError ? (
        <ErrorState error={roles.error} onRetry={() => roles.refetch()} />
      ) : catalog.isError ? (
        <ErrorState error={catalog.error} onRetry={() => catalog.refetch()} />
      ) : items.length === 0 ? (
        <EmptyState title="Belum ada role" />
      ) : (
        <div className="grid gap-4 md:grid-cols-2">
          {items.map((role) => {
            const isOwner = role.code === OWNER;
            return (
              <Card key={role.id}>
                <CardHeader>
                  <CardTitle className="flex items-center gap-2 text-base">
                    <Shield className="size-4 text-muted-foreground" />
                    {role.name}
                    {role.is_system && <Badge variant="secondary">Sistem</Badge>}
                  </CardTitle>
                  <CardDescription>
                    Kode: <code>{role.code}</code> · {isOwner ? "Seluruh permission" : `${role.permissions.length} permission`}
                  </CardDescription>
                  {canManage && !isOwner && (
                    <CardAction>
                      <Button size="sm" variant="outline" disabled={!canCustomRBAC} onClick={() => setEditing(role)}>
                        Ubah permission
                      </Button>
                    </CardAction>
                  )}
                </CardHeader>
                <CardContent>
                  {isOwner ? (
                    <p className="text-sm text-muted-foreground">Owner selalu memiliki akses penuh dan tidak dapat diubah.</p>
                  ) : role.permissions.length === 0 ? (
                    <p className="text-sm text-muted-foreground">Belum ada permission.</p>
                  ) : (
                    <div className="flex flex-wrap gap-1.5">
                      {role.permissions.map((code) => (
                        <Badge key={code} variant="outline" className="font-mono text-xs">
                          {code}
                        </Badge>
                      ))}
                    </div>
                  )}
                </CardContent>
              </Card>
            );
          })}
        </div>
      )}
      {editing && catalog.data && (
        <EditRolePermissionsDialog role={editing} catalog={catalog.data} onClose={() => setEditing(null)} />
      )}
    </div>
  );
}

function EditRolePermissionsDialog({
  role,
  catalog,
  onClose,
}: {
  role: Role;
  catalog: readonly PermissionCatalogItem[];
  onClose: () => void;
}) {
  const { can } = useAuth();
  const update = useUpdateRolePermissions();
  const initial = new Set(role.permissions);
  const [selected, setSelected] = useState<Set<string>>(() => new Set(role.permissions));

  function toggle(code: string) {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(code)) next.delete(code);
      else next.add(code);
      return next;
    });
  }

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={`Ubah permission — ${role.name}`}
      description="Centang permission yang diberikan kepada role ini. Anda hanya dapat menambahkan permission yang Anda miliki."
      submitLabel="Simpan permission"
      canSubmit
      onSubmit={async () => {
        await update.mutateAsync({ roleId: role.id, permissions: [...selected].sort() });
        toast.success(`Permission role ${role.name} diperbarui`);
      }}
    >
      <div className="max-h-[55vh] divide-y overflow-y-auto pr-1 text-sm">
        {catalog.map((perm) => {
          const checked = selected.has(perm.code);
          // Anti-eskalasi: permission baru hanya boleh ditambahkan jika pemanggil memilikinya.
          const canAdd = can(perm.code) || initial.has(perm.code);
          const id = `role-perm-${perm.code}`;
          return (
            <div key={perm.code} className="flex items-start gap-3 py-2">
              <input
                id={id}
                type="checkbox"
                className="mt-1 size-4 accent-primary"
                checked={checked}
                disabled={!checked && !canAdd}
                onChange={() => toggle(perm.code)}
              />
              <div className="min-w-0 flex-1">
                <label htmlFor={id} className="block cursor-pointer font-mono text-xs font-semibold">
                  {perm.code}
                </label>
                <p className="text-xs text-muted-foreground">{perm.description}</p>
              </div>
            </div>
          );
        })}
      </div>
    </FormDialog>
  );
}
