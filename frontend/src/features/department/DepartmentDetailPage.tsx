import { useState } from "react";
import { Link, useParams } from "react-router-dom";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ErrorState, ListSkeleton, PageHeader, StatusBadge, errorMessage } from "@/components/common";
import { OptionSelect } from "@/components/OptionSelect";
import { useAuth } from "@/providers/auth";
import { PERM, canAny } from "@/lib/permissions";
import type { DepartmentDetail } from "@/lib/types";
import { memberOptions, useMembers } from "@/features/member/queries";
import { useDepartmentDetail, useDepartmentMember, useUpdateDepartment } from "./queries";

const STATUS_OPTIONS = [
  { value: "active", label: "Aktif" },
  { value: "inactive", label: "Nonaktif" },
];

export function DepartmentDetailPage() {
  const { id = "" } = useParams();
  const dept = useDepartmentDetail(id);
  if (dept.isPending) return <ListSkeleton rows={4} />;
  if (dept.isError) return <ErrorState error={dept.error} onRetry={() => dept.refetch()} />;
  return <DepartmentView key={dept.data.id} dept={dept.data} />;
}

function DepartmentView({ dept }: { dept: DepartmentDetail }) {
  const { can } = useAuth();
  const canManage = can(PERM.DEPARTMENT_MANAGE);
  const members = useMembers(canAny(can, [PERM.MEMBER_READ, PERM.MEMBER_MANAGE]));
  const update = useUpdateDepartment(dept.id);
  const { add, remove } = useDepartmentMember(dept.id);

  // Isian awal dari data server; key pada pemanggil memastikan form dibuat ulang bila departemen berganti.
  const [name, setName] = useState(dept.name);
  const [status, setStatus] = useState(dept.status);
  const [manager, setManager] = useState(dept.manager_membership_id ?? "");
  const [newMember, setNewMember] = useState("");

  const dirty = name.trim() !== dept.name || status !== dept.status || manager !== (dept.manager_membership_id ?? "");
  const memberIds = new Set(dept.members.map((m) => m.membership_id));
  const candidates = memberOptions(members.data).filter((o) => !memberIds.has(o.value));
  const managerName = members.data?.find((m) => m.membership_id === dept.manager_membership_id)?.full_name;

  function save() {
    if (update.isPending || !name.trim()) return;
    update.mutate(
      {
        name: name.trim(),
        status,
        // null mengosongkan manajer; string kosong tidak diterima backend
        manager_membership_id: manager === "" ? null : manager,
      },
      { onSuccess: () => toast.success("Departemen disimpan") },
    );
  }

  return (
    <div>
      <PageHeader
        breadcrumbs={[
          { label: "Departemen", to: "/departments" },
          { label: dept.name },
        ]}
        title={dept.name}
        description={`Kode ${dept.code}`}
        actions={
          <Button variant="outline" asChild>
            <Link to="/departments">Kembali</Link>
          </Button>
        }
      />
      <div className="grid gap-6 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>Pengaturan</CardTitle>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="space-y-2">
              <Label htmlFor="name">Nama</Label>
              <Input id="name" value={name} maxLength={100} disabled={!canManage} onChange={(e) => setName(e.target.value)} />
            </div>
            <div className="space-y-2">
              <Label htmlFor="status">Status</Label>
              {canManage ? (
                <OptionSelect id="status" value={status} onChange={setStatus} options={STATUS_OPTIONS} />
              ) : (
                <div>
                  <StatusBadge status={dept.status} label={STATUS_OPTIONS.find((o) => o.value === dept.status)?.label} />
                </div>
              )}
            </div>
            <div className="space-y-2">
              <Label htmlFor="manager">Manajer</Label>
              {canManage && members.data ? (
                <OptionSelect id="manager" value={manager} onChange={setManager} options={memberOptions(members.data)} placeholder="Tanpa manajer" noneLabel="Tanpa manajer" />
              ) : (
                <p className="text-sm">{managerName ?? (dept.manager_membership_id ? "—" : "Tanpa manajer")}</p>
              )}
            </div>
            {update.isError && (
              <p role="alert" className="text-sm text-destructive">
                {errorMessage(update.error)}
              </p>
            )}
            {canManage && (
              <Button onClick={save} disabled={!dirty || !name.trim() || update.isPending}>
                {update.isPending ? "Menyimpan..." : "Simpan perubahan"}
              </Button>
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Anggota ({dept.members.length})</CardTitle>
          </CardHeader>
          <CardContent className="space-y-4">
            {canManage && (
              <div className="flex items-center gap-2">
                <OptionSelect
                  ariaLabel="Pilih anggota"
                  value={newMember}
                  onChange={setNewMember}
                  options={candidates}
                  placeholder={members.isError ? "Daftar anggota tidak dapat dimuat" : "Tambah anggota..."}
                  disabled={!members.data}
                />
                <Button
                  disabled={!newMember || add.isPending}
                  onClick={() => add.mutate(newMember, { onSuccess: () => { setNewMember(""); toast.success("Anggota ditambahkan"); } })}
                >
                  Tambah
                </Button>
              </div>
            )}
            {(add.isError || remove.isError) && (
              <p role="alert" className="text-sm text-destructive">
                {errorMessage(add.error ?? remove.error)}
              </p>
            )}
            {dept.members.length === 0 ? (
              <p className="text-sm text-muted-foreground">Belum ada anggota. Hanya anggota departemen yang dapat membuat PR atas nama departemen ini.</p>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Nama</TableHead>
                    <TableHead>Email</TableHead>
                    {canManage && <TableHead className="w-24" />}
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {dept.members.map((m) => (
                    <TableRow key={m.membership_id}>
                      <TableCell>{m.full_name}</TableCell>
                      <TableCell className="text-muted-foreground">{m.email}</TableCell>
                      {canManage && (
                        <TableCell>
                          <Button
                            variant="ghost"
                            size="sm"
                            aria-label={`Keluarkan ${m.full_name}`}
                            disabled={remove.isPending}
                            onClick={() => remove.mutate(m.membership_id, { onSuccess: () => toast.success("Anggota dikeluarkan") })}
                          >
                            Keluarkan
                          </Button>
                        </TableCell>
                      )}
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
