import { Link } from "react-router-dom";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { EmptyState, ErrorState, PageHeader } from "@/components/common";
import { useAuth } from "@/lib/auth";
import { formatDateTime, formatRupiah, PR_STATUS_LABEL } from "@/lib/format";
import { useInbox } from "@/features/approval/queries";
import { PO_STATUS_LABEL } from "@/features/po/POStatusBadge";
import { useDashboard, usagePct, type BudgetLine } from "./queries";

function Stat({ label, value, to, hint, wide }: { label: string; value: React.ReactNode; to?: string; hint?: string; wide?: boolean }) {
  const body = (
    <div className={wide ? "col-span-full rounded-md border p-3" : "rounded-md border p-3"}>
      <div className="text-xs uppercase tracking-wide text-muted-foreground">{label}</div>
      <div className={wide ? "mt-1 break-words text-xl font-semibold tabular-nums" : "mt-1 text-2xl font-semibold tabular-nums"}>{value}</div>
      {hint && <div className="text-xs text-muted-foreground">{hint}</div>}
    </div>
  );
  return to ? (
    <Link to={to} className="block rounded-md hover:bg-muted/50">
      {body}
    </Link>
  ) : (
    body
  );
}

function UsageBar({ line }: { line: Pick<BudgetLine, "amount" | "reserved_amount" | "used_amount"> }) {
  const pct = usagePct(line.amount, line.reserved_amount, line.used_amount);
  return (
    <div className="h-2 w-full rounded-full bg-muted" role="img" aria-label={`${pct}% dari anggaran terpakai atau direservasi`}>
      <div className="h-2 rounded-full bg-primary" style={{ width: `${pct}%` }} />
    </div>
  );
}

export function DashboardPage() {
  const { me } = useAuth();
  const { data, isPending, isError, error, refetch } = useDashboard(null);
  const hasApprovals = data?.approvals !== undefined;
  // tugas teratas hanya dimuat bila pengguna punya tugas approval
  const inbox = useInbox(hasApprovals && (data?.approvals?.pending ?? 0) > 0);
  const topTasks = inbox.data?.pages[0]?.items.slice(0, 5) ?? [];

  if (isPending) {
    return (
      <div>
        <PageHeader title="Dashboard" />
        <div className="grid gap-4 md:grid-cols-2" aria-busy="true" aria-label="Memuat">
          {[0, 1, 2, 3].map((i) => (
            <Skeleton key={i} className="h-40 w-full" />
          ))}
        </div>
      </div>
    );
  }
  if (isError) return <ErrorState error={error} onRetry={() => refetch()} />;

  const { pr, approvals, po, budget } = data;
  const empty = !pr && !approvals && !po && !budget;

  return (
    <div>
      <PageHeader title={`Halo, ${me?.full_name ?? ""}`} description={`Ringkasan organisasi Anda · tahun anggaran ${data.fiscal_year}`} />
      {empty ? (
        <EmptyState title="Belum ada ringkasan untuk Anda" hint="Hubungi admin organisasi untuk mendapat akses." />
      ) : (
        <div className="grid gap-4 lg:grid-cols-2">
          {pr && (
            <Card>
              <CardHeader>
                <CardTitle>Purchase Request {pr.scope === "mine" ? "saya" : "organisasi"}</CardTitle>
              </CardHeader>
              <CardContent>
                <div className="grid grid-cols-2 gap-3 xl:grid-cols-3">
                  {Object.entries(PR_STATUS_LABEL).map(([status, label]) => (
                    <Stat key={status} label={label} value={pr.by_status[status] ?? 0} to={`/purchase-requests?status=${status}`} />
                  ))}
                  <Stat label="Total" value={pr.total} to="/purchase-requests" />
                </div>
              </CardContent>
            </Card>
          )}

          {approvals && (
            <Card>
              <CardHeader>
                <CardTitle>Approval menunggu Anda</CardTitle>
              </CardHeader>
              <CardContent className="space-y-3">
                <Stat label="Tugas tertunda" value={approvals.pending} to="/approvals" />
                {approvals.pending > 0 && inbox.isPending && <Skeleton className="h-16 w-full" />}
                {topTasks.length > 0 && (
                  <ul className="divide-y rounded-md border text-sm">
                    {topTasks.map((t) => (
                      <li key={t.task_id} className="flex items-center justify-between gap-2 px-3 py-2">
                        <Link to={`/purchase-requests/${t.purchase_request_id}`} className="font-medium hover:underline">
                          {t.number ?? "PR"} · {t.title}
                        </Link>
                        <span className="shrink-0 text-xs text-muted-foreground">{formatDateTime(t.submitted_at)}</span>
                      </li>
                    ))}
                  </ul>
                )}
              </CardContent>
            </Card>
          )}

          {po && (
            <Card>
              <CardHeader>
                <CardTitle>Purchase Order</CardTitle>
              </CardHeader>
              <CardContent>
                <div className="grid grid-cols-2 gap-3 xl:grid-cols-3">
                  {Object.entries(PO_STATUS_LABEL).map(([status, label]) => (
                    <Stat key={status} label={label} value={po.by_status[status] ?? 0} to={`/purchase-orders?status=${status}`} />
                  ))}
                  <Stat wide label={`Nilai PO terbit ${data.fiscal_year}`} value={formatRupiah(po.issued_amount)} />
                </div>
              </CardContent>
            </Card>
          )}

          {budget && (
            <Card className="lg:col-span-2">
              <CardHeader>
                <CardTitle>Penggunaan budget {data.fiscal_year}</CardTitle>
              </CardHeader>
              <CardContent className="space-y-4">
                {budget.departments.length === 0 && !budget.organization ? (
                  <EmptyState title={`Belum ada budget tahun ${data.fiscal_year}`} hint="PR tidak dapat disetujui akhir tanpa budget departemennya." />
                ) : (
                  <>
                    <div className="grid grid-cols-2 gap-3 md:grid-cols-3">
                      <Stat wide label="Anggaran departemen" value={formatRupiah(budget.amount)} />
                      <Stat label="Direservasi" value={formatRupiah(budget.reserved_amount)} />
                      <Stat label="Terpakai" value={formatRupiah(budget.used_amount)} />
                      <Stat label="Tersedia" value={formatRupiah(budget.available_amount)} />
                    </div>
                    <ul className="space-y-3">
                      {budget.departments.map((d) => (
                        <li key={d.department_id} className="space-y-1">
                          <div className="flex justify-between text-sm">
                            <Link to={`/budgets?year=${data.fiscal_year}`} className="font-medium hover:underline">
                              {d.department_name}
                            </Link>
                            <span className="tabular-nums text-muted-foreground">
                              {formatRupiah(d.available_amount)} tersedia dari {formatRupiah(d.amount)}
                            </span>
                          </div>
                          <UsageBar line={d} />
                        </li>
                      ))}
                      {budget.organization && (
                        <li className="space-y-1 border-t pt-3">
                          <div className="flex justify-between text-sm">
                            <span className="font-medium">Batas seluruh organisasi</span>
                            <span className="tabular-nums text-muted-foreground">
                              {formatRupiah(budget.organization.available_amount)} tersedia dari {formatRupiah(budget.organization.amount)}
                            </span>
                          </div>
                          <UsageBar line={budget.organization} />
                        </li>
                      )}
                    </ul>
                  </>
                )}
              </CardContent>
            </Card>
          )}
        </div>
      )}
    </div>
  );
}
