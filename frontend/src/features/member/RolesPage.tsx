import { useState } from "react";
import { Plus, Shield, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { CardGridSkeleton, EmptyState, ErrorState, PageHeader, errorMessage } from "@/components/common";
import { FormDialog } from "@/components/FormDialog";
import { ReasonDialog } from "@/components/ReasonDialog";
import { PlanUpgradeNotice } from "@/features/billing/PlanUpgradeNotice";
import { useEntitlements } from "@/features/billing/queries";
import { useAuth } from "@/providers/auth";
import { PERM } from "@/lib/permissions";
import type { PermissionCatalogItem, Role } from "@/lib/types";
import { useCreateRole, useDeleteRole, usePermissionCatalog, useRoles, useUpdateRolePermissions } from "./queries";

const OWNER = "owner";

export function RolesPage() {
  const { can } = useAuth();
  const canManage = can(PERM.ROLE_MANAGE);
  const roles = useRoles(true);
  const catalog = usePermissionCatalog(true);
  const entitlements = useEntitlements();
  const deleteRole = useDeleteRole();
  const [editing, setEditing] = useState<Role | null>(null);
  const [creating, setCreating] = useState(false);
  const [deleting, setDeleting] = useState<Role | null>(null);

  const canCustomRBAC = entitlements.data?.features ? Boolean(entitlements.data.features.custom_rbac) : true;
  const items = roles.data ?? [];

  return (
    <div>
      <PageHeader
        title="Role & Permission"
        description="Kelola daftar permission untuk setiap role organisasi. Role Owner selalu memiliki seluruh permission."
        actions={
          canManage && (
            <Button disabled={!canCustomRBAC || !catalog.data} onClick={() => setCreating(true)}>
              <Plus className="size-4" /> Role baru
            </Button>
          )
        }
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
                    <CardAction className="flex items-center gap-1.5">
                      <Button size="sm" variant="outline" disabled={!canCustomRBAC} onClick={() => setEditing(role)}>
                        Ubah permission
                      </Button>
                      {!role.is_system && (
                        <Button
                          size="sm"
                          variant="ghost"
                          aria-label={`Hapus role ${role.name}`}
                          disabled={!canCustomRBAC}
                          onClick={() => setDeleting(role)}
                        >
                          <Trash2 className="size-4 text-destructive" />
                        </Button>
                      )}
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
      {creating && catalog.data && (
        <CreateRoleDialog catalog={catalog.data} onClose={() => setCreating(false)} />
      )}
      {deleting && (
        <ReasonDialog
          open
          onOpenChange={(o) => !o && setDeleting(null)}
          title={`Hapus role ${deleting.name}?`}
          description="Role kustom hanya dapat dihapus bila tidak lagi dipakai oleh anggota atau undangan aktif."
          confirmLabel="Hapus role"
          destructive
          onConfirm={async () => {
            try {
              await deleteRole.mutateAsync(deleting.id);
              toast.success(`Role ${deleting.name} dihapus`);
            } catch (err) {
              toast.error(errorMessage(err));
              throw err;
            }
          }}
        />
      )}
    </div>
  );
}

function slugRoleCode(name: string): string {
  return name
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "_")
    .replace(/^_+|_+$/g, "")
    .slice(0, 40);
}

function CreateRoleDialog({ catalog, onClose }: { catalog: PermissionCatalogItem[]; onClose: () => void }) {
  const { permissions: myPerms } = useAuth();
  const create = useCreateRole();
  const [name, setName] = useState("");
  const [code, setCode] = useState("");
  const [codeEdited, setCodeEdited] = useState(false);
  const [selected, setSelected] = useState<Set<string>>(() => new Set());

  const groups = new Map<string, PermissionCatalogItem[]>();
  for (const item of catalog) {
    const mod = item.code.split(".")[0] ?? "lainnya";
    const arr = groups.get(mod) ?? [];
    arr.push(item);
    groups.set(mod, arr);
  }

  function toggle(permCode: string) {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(permCode)) next.delete(permCode);
      else next.add(permCode);
      return next;
    });
  }

  const effectiveCode = codeEdited ? code.trim().toLowerCase() : slugRoleCode(name);

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title="Buat role kustom"
      description="Tambahkan role khusus organisasi beserta permission yang diizinkan."
      submitLabel="Buat role"
      canSubmit={name.trim().length >= 2 && /^[a-z][a-z0-9_-]{1,39}$/.test(effectiveCode) && effectiveCode !== "owner"}
      onSubmit={async () => {
        await create.mutateAsync({ code: effectiveCode, name: name.trim(), permissions: [...selected] });
        toast.success(`Role ${name.trim()} dibuat`);
      }}
    >
      <div className="space-y-4">
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="space-y-1.5">
            <Label htmlFor="role-name">Nama role</Label>
            <Input
              id="role-name"
              placeholder="Mis. Auditor Internal"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="role-code">Kode role</Label>
            <Input
              id="role-code"
              className="font-mono text-xs"
              placeholder="auditor_internal"
              value={effectiveCode}
              onChange={(e) => {
                setCodeEdited(true);
                setCode(e.target.value);
              }}
            />
          </div>
        </div>
        <div className="max-h-64 space-y-3 overflow-y-auto rounded-md border p-3">
          {[...groups.entries()].map(([mod, list]) => (
            <div key={mod} className="space-y-1.5">
              <div className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">{mod}</div>
              <div className="grid gap-1.5 sm:grid-cols-2">
                {list.map((p) => {
                  const allowed = myPerms.has(p.code);
                  return (
                    <label
                      key={p.code}
                      htmlFor={`new-role-perm-${p.code}`}
                      className={`flex items-start gap-2 rounded p-1 text-xs ${allowed ? "cursor-pointer hover:bg-muted/60" : "opacity-50"}`}
                    >
                      <input
                        id={`new-role-perm-${p.code}`}
                        type="checkbox"
                        checked={selected.has(p.code)}
                        disabled={!allowed}
                        onChange={() => toggle(p.code)}
                        className="mt-0.5"
                      />
                      <code className="font-mono">{p.code}</code>
                    </label>
                  );
                })}
              </div>
            </div>
          ))}
        </div>
      </div>
    </FormDialog>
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
