import { useEffect, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EmptyState, ErrorState, PageHeader, StatusBadge, TableSkeleton } from "@/components/common";
import { FormDialog } from "@/components/FormDialog";
import { OptionSelect } from "@/components/OptionSelect";
import { useAuth } from "@/providers/auth";
import { PERM, canAny } from "@/lib/permissions";
import { useDebouncedValue } from "@/hooks/useDebouncedValue";
import { memberOptions, useMembers } from "@/features/member/queries";
import type { DepartmentFull } from "@/lib/types";
import { useCreateDepartment, useDepartmentList, useUpdateDepartment } from "./queries";

const STATUS_LABEL: Record<string, string> = { active: "Aktif", inactive: "Nonaktif" };
const ALL = "";

export function DepartmentsPage() {
  const { can } = useAuth();
  const canManage = can(PERM.DEPARTMENT_MANAGE);
  const [params, setParams] = useSearchParams();
  const status = params.get("status") ?? ALL;
  const q = params.get("q") ?? "";
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<DepartmentFull | null>(null);

  const setParam = (key: string, value: string) =>
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        if (value === "") next.delete(key);
        else next.set(key, value);
        return next;
      },
      { replace: true },
    );

  const [qInput, setQInput] = useState(q);
  const debouncedQ = useDebouncedValue(qInput, 300);
  useEffect(() => {
    if (debouncedQ.trim() !== q) setParam("q", debouncedQ.trim());
    // eslint-disable-next-line react-hooks/exhaustive-deps -- hanya bereaksi pada nilai yang sudah di-debounce
  }, [debouncedQ]);

  const list = useDepartmentList({ status, q });
  const rows = list.data?.pages.flatMap((p) => p.items) ?? [];
  const members = useMembers(canAny(can, [PERM.MEMBER_READ, PERM.MEMBER_MANAGE]));
  const memberName = new Map(members.data?.map((m) => [m.membership_id, m.full_name]));

  return (
    <div>
      <PageHeader
        title="Departemen"
        description="Unit organisasi pemilik PR dan budget."
        actions={
          canManage && (
            <Button onClick={() => setCreating(true)}>
              <Plus className="size-4" /> Departemen baru
            </Button>
          )
        }
      />
      <div className="mb-4 flex flex-wrap items-center gap-2">
        <Input className="w-full sm:w-64" placeholder="Cari nama atau kode..." aria-label="Cari" value={qInput} onChange={(e) => setQInput(e.target.value)} />
        <OptionSelect
          ariaLabel="Filter status"
          className="w-40"
          value={status}
          onChange={(v) => setParam("status", v)}
          noneLabel="Semua status"
          options={Object.entries(STATUS_LABEL).map(([value, label]) => ({ value, label }))}
        />
      </div>

      {list.isPending ? (
        <TableSkeleton rows={5} cols={4} />
      ) : list.isError ? (
        <ErrorState error={list.error} onRetry={() => list.refetch()} />
      ) : rows.length === 0 ? (
        <EmptyState title="Belum ada departemen" hint={q || status ? "Ubah filter pencarian Anda." : "Buat departemen pertama untuk mulai menerima PR."} />
      ) : (
        <>
          <div className="rounded-lg border bg-background">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Kode</TableHead>
                  <TableHead>Nama</TableHead>
                  <TableHead>Manajer</TableHead>
                  <TableHead>Status</TableHead>
                  {canManage && <TableHead className="w-1" />}
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((d) => (
                  <TableRow key={d.id}>
                    <TableCell className="font-mono text-xs">{d.code}</TableCell>
                    <TableCell>
                      <Link to={`/departments/${d.id}`} className="font-medium hover:underline">
                        {d.name}
                      </Link>
                    </TableCell>
                    <TableCell>{d.manager_membership_id ? (memberName.get(d.manager_membership_id) ?? "—") : "—"}</TableCell>
                    <TableCell>
                      <StatusBadge status={d.status} label={STATUS_LABEL[d.status] ?? d.status} />
                    </TableCell>
                    {canManage && (
                      <TableCell className="text-right">
                        <Button variant="ghost" size="sm" onClick={() => setEditing(d)}>
                          Ubah
                        </Button>
                      </TableCell>
                    )}
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
          {list.hasNextPage && (
            <div className="mt-4 text-center">
              <Button variant="outline" onClick={() => list.fetchNextPage()} disabled={list.isFetchingNextPage}>
                {list.isFetchingNextPage ? "Memuat..." : "Muat lebih banyak"}
              </Button>
            </div>
          )}
        </>
      )}

      {creating && <CreateDepartmentDialog onClose={() => setCreating(false)} />}
      {editing && <EditDepartmentDialog dept={editing} onClose={() => setEditing(null)} />}
    </div>
  );
}

function EditDepartmentDialog({ dept, onClose }: { dept: DepartmentFull; onClose: () => void }) {
  const { can } = useAuth();
  const update = useUpdateDepartment(dept.id);
  const members = useMembers(can(PERM.MEMBER_READ));
  const [name, setName] = useState(dept.name);
  const [status, setStatus] = useState(dept.status);
  const [manager, setManager] = useState(dept.manager_membership_id ?? "");

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={`Ubah departemen — ${dept.code}`}
      submitLabel="Simpan"
      canSubmit={name.trim().length > 0}
      onSubmit={async () => {
        await update.mutateAsync({
          name: name.trim(),
          status,
          manager_membership_id: manager || null,
        });
        toast.success("Departemen diperbarui");
      }}
    >
      <div className="space-y-3">
        <div className="space-y-1.5">
          <Label htmlFor="edit-dept-name">Nama departemen</Label>
          <Input id="edit-dept-name" value={name} onChange={(e) => setName(e.target.value)} />
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="edit-dept-status">Status</Label>
          <OptionSelect
            id="edit-dept-status"
            ariaLabel="Status departemen"
            value={status}
            onChange={setStatus}
            options={Object.entries(STATUS_LABEL).map(([value, label]) => ({ value, label }))}
          />
        </div>
        {can(PERM.MEMBER_READ) && (
          <div className="space-y-1.5">
            <Label htmlFor="edit-dept-mgr">Manajer (opsional)</Label>
            <OptionSelect
              id="edit-dept-mgr"
              ariaLabel="Manajer departemen"
              value={manager}
              onChange={setManager}
              noneLabel="Tanpa manajer"
              options={(members.data ?? []).filter((m) => m.status === "active").map((m) => ({ value: m.membership_id, label: m.full_name }))}
            />
          </div>
        )}
      </div>
    </FormDialog>
  );
}

function CreateDepartmentDialog({ onClose }: { onClose: () => void }) {
  const { can } = useAuth();
  const create = useCreateDepartment();
  const members = useMembers(canAny(can, [PERM.MEMBER_READ, PERM.MEMBER_MANAGE]));
  const [code, setCode] = useState("");
  const [name, setName] = useState("");
  const [manager, setManager] = useState("");
  const valid = code.trim() !== "" && name.trim() !== "";

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title="Departemen baru"
      description="Kode unik per organisasi dan tidak dapat diubah setelah dibuat."
      submitLabel="Buat"
      canSubmit={valid}
      onSubmit={async () => {
        await create.mutateAsync({ code: code.trim(), name: name.trim(), manager_membership_id: manager || undefined });
        toast.success("Departemen dibuat");
      }}
    >
      <div className="space-y-2">
        <Label htmlFor="dept-code">Kode (wajib)</Label>
        <Input id="dept-code" value={code} maxLength={20} onChange={(e) => setCode(e.target.value)} />
      </div>
      <div className="space-y-2">
        <Label htmlFor="dept-name">Nama (wajib)</Label>
        <Input id="dept-name" value={name} maxLength={100} onChange={(e) => setName(e.target.value)} />
      </div>
      <div className="space-y-2">
        <Label htmlFor="dept-manager">Manajer (opsional)</Label>
        <OptionSelect
          id="dept-manager"
          value={manager}
          onChange={setManager}
          options={memberOptions(members.data)}
          placeholder="Tanpa manajer"
          noneLabel="Tanpa manajer"
        />
      </div>
    </FormDialog>
  );
}
