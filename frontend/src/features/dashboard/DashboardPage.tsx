import { useState } from "react";
import { Link } from "react-router-dom";
import { ArrowRight, Calendar, ClipboardCheck, FileText, Plus, ShoppingCart, Wallet } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { EmptyState, ErrorState, PageHeader } from "@/components/common";
import { OptionSelect } from "@/components/OptionSelect";
import { useAuth } from "@/providers/auth";
import { formatDateTime, formatRupiah, PR_STATUS_LABEL } from "@/lib/format";
import { PERM } from "@/lib/permissions";
import { cn } from "@/lib/utils";
import { useInbox } from "@/features/approval/queries";
import { PO_STATUS_LABEL } from "@/features/po/POStatusBadge";
import { useDashboard, usagePct, type BudgetLine } from "./queries";

function Stat({ label, value, to, hint, wide }: { label: string; value: React.ReactNode; to?: string; hint?: string; wide?: boolean }) {
  const body = (
    <div className={cn("rounded-lg border bg-background p-3 transition-colors", wide && "col-span-full", to && "hover:border-primary/40 hover:bg-muted/40")}>
      <div className="text-[11px] font-medium uppercase tracking-wide text-muted-foreground">{label}</div>
      <div className={cn("mt-1 font-semibold tabular-nums", wide ? "break-words text-xl" : "text-2xl")}>{value}</div>
      {hint && <div className="mt-0.5 text-xs text-muted-foreground">{hint}</div>}
    </div>
  );
  return to ? (
    <Link to={to} className="block rounded-lg">
      {body}
    </Link>
  ) : (
    body
  );
}

function KpiCard({
  label,
  value,
  sub,
  icon: Icon,
  tone,
  to,
}: {
  label: string;
  value: React.ReactNode;
  sub?: string;
  icon: typeof FileText;
  tone: "primary" | "amber" | "emerald" | "rose";
  to?: string;
}) {
  const toneClass = {
    primary: "bg-primary/10 text-primary",
    amber: "bg-amber-100 text-amber-700",
    emerald: "bg-emerald-100 text-emerald-700",
    rose: "bg-red-100 text-red-700",
  }[tone];

  const card = (
    <div
      className={cn(
        "flex items-start justify-between gap-3 rounded-xl border bg-card p-4 shadow-xs transition-all",
        to && "hover:border-primary/40 hover:shadow-sm",
      )}
    >
      <div className="min-w-0">
        <p className="text-xs font-medium text-muted-foreground">{label}</p>
        <p className="mt-1.5 truncate text-2xl font-bold tracking-tight tabular-nums">{value}</p>
        {sub && <p className="mt-1 text-xs text-muted-foreground">{sub}</p>}
      </div>
      <span className={cn("flex size-10 shrink-0 items-center justify-center rounded-lg", toneClass)}>
        <Icon className="size-5" aria-hidden="true" />
      </span>
    </div>
  );

  return to ? (
    <Link to={to} className="block rounded-xl">
      {card}
    </Link>
  ) : (
    card
  );
}

function UsageBar({ line }: { line: Pick<BudgetLine, "amount" | "reserved_amount" | "used_amount"> }) {
  const total = Number(line.amount);
  const used = Number(line.used_amount);
  const reserved = Number(line.reserved_amount);
  const pct = usagePct(line.amount, line.reserved_amount, line.used_amount);
  const usedPct = total > 0 ? Math.max(0, Math.min(100, (used / total) * 100)) : 0;
  const resPct = total > 0 ? Math.max(0, Math.min(100 - usedPct, (reserved / total) * 100)) : 0;
  const critical = pct >= 90;
  const warn = pct >= 75 && pct < 90;

  return (
    <div className="flex items-center gap-3">
      <div
        className="flex h-2.5 flex-1 overflow-hidden rounded-full bg-muted"
        role="img"
        aria-label={`${pct}% dari anggaran terpakai atau direservasi`}
      >
        {usedPct > 0 && (
          <div
            className={cn("h-full transition-all", critical ? "bg-red-500" : "bg-primary")}
            style={{ width: `${usedPct}%` }}
          />
        )}
        {resPct > 0 && <div className="h-full bg-amber-400 transition-all" style={{ width: `${resPct}%` }} />}
      </div>
      <span
        className={cn(
          "w-10 shrink-0 text-right text-xs font-semibold tabular-nums",
          critical ? "text-red-600" : warn ? "text-amber-700" : "text-muted-foreground",
        )}
      >
        {pct}%
      </span>
    </div>
  );
}

export function DashboardPage() {
  const { me, can } = useAuth();
  const [selectedYear, setSelectedYear] = useState<number | null>(null);
  const { data, isPending, isError, error, refetch } = useDashboard(selectedYear);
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
            <Skeleton key={i} className="h-40 w-full rounded-xl" />
          ))}
        </div>
      </div>
    );
  }
  if (isError) return <ErrorState error={error} onRetry={() => refetch()} />;

  const { pr, approvals, po, budget } = data;
  const empty = !pr && !approvals && !po && !budget;
  const currentYear = data.fiscal_year;
  const yearOptions = [currentYear - 1, currentYear, currentYear + 1].map((y) => ({
    value: String(y),
    label: `Tahun ${y}`,
  }));
  const budgetPct = budget ? usagePct(budget.amount, budget.reserved_amount, budget.used_amount) : 0;

  return (
    <div>
      <PageHeader
        title={`Halo, ${me?.full_name ?? ""}`}
        description={`Ringkasan organisasi Anda · tahun anggaran ${data.fiscal_year}`}
        actions={
          <>
            <div className="flex items-center gap-1.5">
              <Calendar className="size-4 text-muted-foreground" aria-hidden="true" />
              <OptionSelect
                ariaLabel="Tahun anggaran"
                className="w-32 bg-background"
                value={String(selectedYear ?? data.fiscal_year)}
                onChange={(v) => setSelectedYear(Number(v))}
                options={yearOptions}
              />
            </div>
            {can(PERM.PR_CREATE) && (
              <Button asChild>
                <Link to="/purchase-requests/new">
                  <Plus className="size-4" /> Buat PR
                </Link>
              </Button>
            )}
          </>
        }
      />

      {empty ? (
        <EmptyState title="Belum ada ringkasan untuk Anda" hint="Hubungi admin organisasi untuk mendapat akses." />
      ) : (
        <div className="space-y-6">
          {/* Baris KPI utama */}
          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            {pr && (
              <KpiCard
                label={pr.scope === "mine" ? "Total PR saya" : "Total PR organisasi"}
                value={pr.total}
                sub={`${pr.by_status.in_approval ?? 0} dalam approval · ${pr.by_status.draft ?? 0} draft`}
                icon={FileText}
                tone="primary"
                to="/purchase-requests"
              />
            )}
            {approvals && (
              <KpiCard
                label="Menunggu approval"
                value={approvals.pending}
                sub={approvals.pending > 0 ? "Perlu keputusan Anda" : "Semua tugas selesai"}
                icon={ClipboardCheck}
                tone={approvals.pending > 0 ? "amber" : "emerald"}
                to="/approvals"
              />
            )}
            {po && (
              <KpiCard
                label={`Nilai PO terbit (${data.fiscal_year})`}
                value={formatRupiah(po.issued_amount)}
                sub={`${po.by_status.issued ?? 0} terbit · ${po.by_status.draft ?? 0} draft`}
                icon={ShoppingCart}
                tone="emerald"
                to="/purchase-orders"
              />
            )}
            {budget && (
              <KpiCard
                label="Sisa budget departemen"
                value={formatRupiah(budget.available_amount)}
                sub={`${budgetPct}% terpakai & direservasi`}
                icon={Wallet}
                tone={budgetPct >= 90 ? "rose" : budgetPct >= 75 ? "amber" : "primary"}
                to={`/budgets?year=${data.fiscal_year}`}
              />
            )}
          </div>

          <div className="grid gap-4 lg:grid-cols-2">
            {pr && (
              <Card className="shadow-xs">
                <CardHeader className="pb-3">
                  <CardTitle className="flex items-center gap-2 text-base">
                    <FileText className="size-4 text-primary" aria-hidden="true" />
                    Purchase Request {pr.scope === "mine" ? "saya" : "organisasi"}
                  </CardTitle>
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
              <Card className="shadow-xs">
                <CardHeader className="pb-3">
                  <CardTitle className="flex items-center gap-2 text-base">
                    <ClipboardCheck className="size-4 text-amber-600" aria-hidden="true" />
                    Approval menunggu Anda
                  </CardTitle>
                </CardHeader>
                <CardContent className="space-y-3">
                  <Stat label="Tugas tertunda" value={approvals.pending} to="/approvals" />
                  {approvals.pending > 0 && inbox.isPending && <Skeleton className="h-16 w-full" />}
                  {topTasks.length > 0 && (
                    <ul className="divide-y rounded-lg border text-sm">
                      {topTasks.map((t) => (
                        <li key={t.task_id} className="flex items-center justify-between gap-2 px-3 py-2.5 transition-colors hover:bg-muted/40">
                          <Link to={`/purchase-requests/${t.purchase_request_id}`} className="inline-flex min-w-0 items-center gap-1.5 font-medium hover:text-primary hover:underline">
                            <span className="truncate">
                              {t.number ?? "PR"} · {t.title}
                            </span>
                            <ArrowRight className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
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
              <Card className="shadow-xs">
                <CardHeader className="pb-3">
                  <CardTitle className="flex items-center gap-2 text-base">
                    <ShoppingCart className="size-4 text-emerald-600" aria-hidden="true" />
                    Purchase Order
                  </CardTitle>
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
              <Card className="shadow-xs lg:col-span-2">
                <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2 pb-3">
                  <CardTitle className="flex items-center gap-2 text-base">
                    <Wallet className="size-4 text-primary" aria-hidden="true" />
                    Penggunaan budget {data.fiscal_year}
                  </CardTitle>
                  <div className="flex items-center gap-4 text-xs text-muted-foreground">
                    <span className="inline-flex items-center gap-1.5">
                      <span className="size-2.5 rounded-full bg-primary" aria-hidden="true" /> Terpakai
                    </span>
                    <span className="inline-flex items-center gap-1.5">
                      <span className="size-2.5 rounded-full bg-amber-400" aria-hidden="true" /> Direservasi
                    </span>
                    <span className="inline-flex items-center gap-1.5">
                      <span className="size-2.5 rounded-full bg-muted" aria-hidden="true" /> Tersedia
                    </span>
                  </div>
                </CardHeader>
                <CardContent className="space-y-5">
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
                      <ul className="space-y-3.5">
                        {budget.departments.map((d) => (
                          <li key={d.department_id} className="space-y-1.5">
                            <div className="flex flex-wrap justify-between gap-2 text-sm">
                              <Link to={`/budgets?year=${data.fiscal_year}`} className="font-medium hover:text-primary hover:underline">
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
                          <li className="space-y-1.5 border-t pt-3.5">
                            <div className="flex flex-wrap justify-between gap-2 text-sm">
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
        </div>
      )}
    </div>
  );
}
