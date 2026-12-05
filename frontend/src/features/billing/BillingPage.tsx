import { useState } from "react";
import { AlertTriangle, Check, CreditCard, ExternalLink, Printer, Sparkles, Users, X } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EmptyState, ErrorState, PageHeader, errorMessage } from "@/components/common";
import { PageSkeleton } from "@/components/Skeletons";
import { formatDate, formatRupiah } from "@/lib/format";
import { cn } from "@/lib/utils";
import { useAuth } from "@/providers/auth";
import { InvoicePrintSheet } from "./InvoicePrintSheet";
import { useCancelSubscription, useCheckoutPlan, useInvoices, usePlans, useSubscription } from "./queries";
import type { InvoiceStatus, Plan, PlanCode, SubscriptionInvoice, SubscriptionStatus } from "./types";

const SUB_STATUS_META: Record<SubscriptionStatus, { label: string; className: string }> = {
  active: {
    label: "Aktif",
    className: "bg-emerald-50 text-emerald-800 border-emerald-200 dark:bg-emerald-950/60 dark:text-emerald-300 dark:border-emerald-800",
  },
  trialing: {
    label: "Masa Percobaan",
    className: "bg-blue-50 text-blue-800 border-blue-200 dark:bg-blue-950/60 dark:text-blue-300 dark:border-blue-800",
  },
  past_due: {
    label: "Tertunggak",
    className: "bg-amber-50 text-amber-800 border-amber-200 dark:bg-amber-950/60 dark:text-amber-300 dark:border-amber-800",
  },
  cancelled: {
    label: "Dibatalkan",
    className: "bg-zinc-100 text-zinc-600 border-zinc-200 dark:bg-zinc-800/60 dark:text-zinc-400 dark:border-zinc-700",
  },
};

const INVOICE_STATUS_META: Record<InvoiceStatus, { label: string; className: string }> = {
  paid: {
    label: "Lunas",
    className: "bg-emerald-50 text-emerald-800 border-emerald-200 dark:bg-emerald-950/60 dark:text-emerald-300 dark:border-emerald-800",
  },
  open: {
    label: "Menunggu",
    className: "bg-amber-50 text-amber-800 border-amber-200 dark:bg-amber-950/60 dark:text-amber-300 dark:border-amber-800",
  },
  failed: {
    label: "Gagal",
    className: "bg-red-50 text-red-800 border-red-200 dark:bg-red-950/60 dark:text-red-300 dark:border-red-800",
  },
  void: {
    label: "Batal",
    className: "bg-zinc-100 text-zinc-600 border-zinc-200 dark:bg-zinc-800/60 dark:text-zinc-400 dark:border-zinc-700",
  },
};

const PLAN_DESCRIPTIONS: Record<PlanCode, string> = {
  starter: "Cocok untuk tim kecil yang mulai menata alur Purchase Request hingga Purchase Order.",
  growth: "Untuk perusahaan berkembang yang membutuhkan workflow per departemen, RBAC kustom, dan notifikasi email.",
  enterprise: "Skala besar tanpa batas anggota dengan dukungan integrasi dan SLA khusus.",
};

const FEATURE_ROWS: readonly { key: string; label: string; alwaysOn?: boolean }[] = [
  { key: "core_procurement", label: "Purchase Request, Approval default, & Multi-PO", alwaysOn: true },
  { key: "budget_control", label: "Budget Control & Ledger atomik" },
  { key: "quotation_multi_po", label: "Perbandingan Quotation & Vendor" },
  { key: "workflow_override", label: "Workflow override per departemen" },
  { key: "custom_rbac", label: "RBAC kustom & override permission" },
  { key: "email_notifications", label: "Notifikasi email SMTP otomatis" },
];

function formatPlanPrice(plan: Plan): { primary: string; suffix?: string } {
  if (plan.billing_interval === "custom") return { primary: "Kustom" };
  if (plan.price_idr === 0) return { primary: "Gratis" };
  return { primary: formatRupiah(plan.price_idr), suffix: "/ bulan" };
}

export function BillingPage() {
  const { activeMembership } = useAuth();
  const [cursor, setCursor] = useState<string | undefined>(undefined);
  const [pendingPlan, setPendingPlan] = useState<Exclude<PlanCode, "enterprise"> | null>(null);
  const [confirmCancel, setConfirmCancel] = useState(false);
  const [pendingPaymentUrl, setPendingPaymentUrl] = useState<string | null>(null);
  const [printInvoice, setPrintInvoice] = useState<SubscriptionInvoice | null>(null);

  const subQ = useSubscription(true);
  const plansQ = usePlans();
  const invQ = useInvoices(cursor);

  const checkout = useCheckoutPlan();
  const cancelSub = useCancelSubscription();

  if (subQ.isLoading || plansQ.isLoading) return <PageSkeleton />;
  if (subQ.isError) return <ErrorState error={subQ.error} onRetry={() => void subQ.refetch()} />;
  if (plansQ.isError) return <ErrorState error={plansQ.error} onRetry={() => void plansQ.refetch()} />;
  if (!subQ.data) return <PageSkeleton />;

  const sub = subQ.data;
  const plans = plansQ.data ?? [];
  const invoices = invQ.data?.items ?? [];
  const nextInvoiceCursor = invQ.data?.next_cursor;
  const statusMeta = SUB_STATUS_META[sub.status] ?? SUB_STATUS_META.active;

  const usedSeats = sub.usage.active_members + sub.usage.pending_invitations;
  const maxSeats = sub.usage.max_active_members;
  const seatPct = maxSeats ? Math.min(100, Math.round((usedSeats / maxSeats) * 100)) : 0;
  const isOverLimit = maxSeats !== null && usedSeats >= maxSeats;
  const isNearLimit = maxSeats !== null && seatPct >= 80 && !isOverLimit;

  async function onConfirmPlanChange() {
    if (!pendingPlan) return;
    try {
      const res = await checkout.mutateAsync(pendingPlan);
      if (res.payment_url) {
        setPendingPaymentUrl(res.payment_url);
        toast.success("Sesi pembayaran Midtrans dibuat. Silakan selesaikan pembayaran pada tautan yang tersedia.");
        window.open(res.payment_url, "_blank", "noopener,noreferrer");
      } else {
        setPendingPaymentUrl(null);
        toast.success(pendingPlan === "growth" ? "Paket berhasil ditingkatkan ke Growth." : "Paket berhasil diubah ke Starter.");
      }
      setPendingPlan(null);
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  async function onConfirmCancel() {
    try {
      await cancelSub.mutateAsync();
      toast.success("Pembatalan langganan dijadwalkan di akhir periode aktif.");
      setConfirmCancel(false);
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  function onPrintInvoice(inv: SubscriptionInvoice) {
    setPrintInvoice(inv);
    window.setTimeout(() => window.print(), 50);
  }

  return (
    <div>
      {printInvoice && (
        <InvoicePrintSheet invoice={printInvoice} organizationName={activeMembership?.organization_name ?? "Organisasi"} />
      )}
      <div className="space-y-8 print:hidden">
      <PageHeader
        title="Langganan & Billing"
        description="Kelola paket langganan organisasi, pantau kuota anggota, dan lihat riwayat tagihan."
      />

      {pendingPaymentUrl && (
        <div
          role="status"
          className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-primary/40 bg-primary/5 px-4 py-3 text-sm"
        >
          <div>
            <p className="font-medium">Menunggu pembayaran Midtrans</p>
            <p className="text-xs text-muted-foreground">
              Selesaikan pembayaran pada halaman Midtrans. Paket akan aktif otomatis setelah pembayaran terkonfirmasi.
            </p>
          </div>
          <Button asChild size="sm">
            <a href={pendingPaymentUrl} target="_blank" rel="noreferrer">
              Lanjutkan Pembayaran <ExternalLink className="size-3.5" />
            </a>
          </Button>
        </div>
      )}

      {/* Kartu Paket Aktif */}
      <Card>
        <CardHeader className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
          <div className="space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <CardTitle className="flex items-center gap-2 text-lg">
                <CreditCard className="size-5 text-primary" />
                Paket {sub.plan_name}
              </CardTitle>
              <Badge variant="outline" className={cn("font-medium", statusMeta.className)}>
                {statusMeta.label}
              </Badge>
              {sub.cancel_at_period_end && (
                <Badge variant="outline" className="border-amber-300 bg-amber-50 text-amber-800 dark:border-amber-800 dark:bg-amber-950/60 dark:text-amber-300">
                  Berakhir di akhir periode
                </Badge>
              )}
            </div>
            <CardDescription>
              {sub.current_period_end
                ? sub.cancel_at_period_end
                  ? `Akses paket ${sub.plan_name} berlaku hingga ${formatDate(sub.current_period_end)}, lalu otomatis turun ke Starter.`
                  : `Perpanjangan periode berikutnya pada ${formatDate(sub.current_period_end)}.`
                : "Paket gratis aktif tanpa batas waktu."}
            </CardDescription>
          </div>
          {sub.plan_code !== "starter" && !sub.cancel_at_period_end && (
            <Button variant="outline" size="sm" onClick={() => setConfirmCancel(true)}>
              Batalkan perpanjangan
            </Button>
          )}
        </CardHeader>
        <CardContent className="space-y-4">
          {sub.status === "past_due" && (
            <div
              role="alert"
              className="flex items-start gap-2.5 rounded-lg border border-amber-300 bg-amber-50 p-3 text-sm text-amber-900 dark:border-amber-800 dark:bg-amber-950/50 dark:text-amber-200"
            >
              <AlertTriangle className="mt-0.5 size-4 shrink-0" />
              <div>
                <p className="font-medium">Pembayaran langganan tertunggak.</p>
                <p className="text-xs opacity-90">
                  {sub.grace_period_ends_at
                    ? `Selesaikan pembayaran sebelum ${formatDate(sub.grace_period_ends_at)} agar organisasi tidak otomatis turun ke paket Starter.`
                    : "Segera selesaikan pembayaran agar fitur lanjutan tetap aktif."}
                </p>
              </div>
            </div>
          )}

          {/* Progress Bar Pemakaian Kuota Anggota */}
          <div className="rounded-lg border bg-muted/30 p-4">
            <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
              <div className="flex items-center gap-2 font-medium">
                <Users className="size-4 text-muted-foreground" />
                Pemakaian Kuota Anggota
              </div>
              <div className="font-mono text-sm">
                <span className={cn("font-semibold", isOverLimit && "text-destructive", isNearLimit && "text-amber-600 dark:text-amber-400")}>
                  {usedSeats}
                </span>
                <span className="text-muted-foreground"> / {maxSeats !== null ? `${maxSeats} anggota` : "Tidak terbatas"}</span>
              </div>
            </div>

            {maxSeats !== null && (
              <div
                className="mt-2.5 h-2.5 w-full overflow-hidden rounded-full bg-muted"
                role="progressbar"
                aria-valuenow={usedSeats}
                aria-valuemin={0}
                aria-valuemax={maxSeats}
                aria-label="Pemakaian kuota anggota"
              >
                <div
                  className={cn(
                    "h-full rounded-full transition-all",
                    isOverLimit ? "bg-destructive" : isNearLimit ? "bg-amber-500" : "bg-primary",
                  )}
                  style={{ width: `${seatPct}%` }}
                />
              </div>
            )}

            <p className="mt-2 text-xs text-muted-foreground">
              {sub.usage.active_members} anggota aktif
              {sub.usage.pending_invitations > 0 ? ` + ${sub.usage.pending_invitations} undangan menunggu` : ""}.
              {isOverLimit && " Kuota penuh — upgrade paket untuk mengundang anggota baru."}
            </p>
          </div>
        </CardContent>
      </Card>

      {/* Perbandingan Paket */}
      <section aria-labelledby="plans-heading" className="space-y-4">
        <div>
          <h2 id="plans-heading" className="text-lg font-semibold tracking-tight">
            Pilihan Paket
          </h2>
          <p className="text-sm text-muted-foreground">
            Perubahan paket aman terhadap data historis PR, PO, Quotation, Budget, dan Audit Trail.
          </p>
        </div>

        <div className="grid gap-4 lg:grid-cols-3">
          {plans.map((plan) => {
            const isCurrent = plan.code === sub.plan_code;
            const isGrowth = plan.code === "growth";
            const price = formatPlanPrice(plan);

            return (
              <Card
                key={plan.code}
                className={cn(
                  "flex flex-col",
                  isGrowth && "border-primary/60 shadow-sm",
                  isCurrent && "ring-1 ring-primary/40",
                )}
              >
                <CardHeader>
                  <div className="flex items-center justify-between gap-2">
                    <CardTitle className="text-base">{plan.name}</CardTitle>
                    {isCurrent ? (
                      <Badge variant="secondary">Paket Aktif</Badge>
                    ) : isGrowth ? (
                      <Badge className="gap-1">
                        <Sparkles className="size-3" /> Populer
                      </Badge>
                    ) : null}
                  </div>
                  <div className="mt-2 flex items-baseline gap-1">
                    <span className="text-2xl font-bold tracking-tight">{price.primary}</span>
                    {price.suffix && <span className="text-xs text-muted-foreground">{price.suffix}</span>}
                  </div>
                  <CardDescription className="pt-1">{PLAN_DESCRIPTIONS[plan.code]}</CardDescription>
                </CardHeader>

                <CardContent className="flex-1 space-y-2.5 text-sm">
                  <div className="flex items-center gap-2 font-medium">
                    <Users className="size-4 text-primary" />
                    <span>
                      {plan.max_active_members !== null ? `Hingga ${plan.max_active_members} anggota aktif` : "Anggota tidak terbatas"}
                    </span>
                  </div>
                  <ul className="space-y-2 pt-1">
                    {FEATURE_ROWS.map((feat) => {
                      const included = feat.alwaysOn || Boolean(plan.features[feat.key]);
                      return (
                        <li
                          key={feat.key}
                          className={cn("flex items-start gap-2 text-xs", included ? "text-foreground" : "text-muted-foreground/70")}
                        >
                          {included ? (
                            <Check className="mt-0.5 size-3.5 shrink-0 text-emerald-600 dark:text-emerald-400" />
                          ) : (
                            <X className="mt-0.5 size-3.5 shrink-0 text-muted-foreground/60" />
                          )}
                          <span>{feat.label}</span>
                        </li>
                      );
                    })}
                  </ul>
                </CardContent>

                <CardFooter>
                  {isCurrent ? (
                    <Button className="w-full" variant="secondary" disabled>
                      Paket Aktif
                    </Button>
                  ) : plan.code === "enterprise" ? (
                    <Button asChild className="w-full" variant="outline">
                      <a href="mailto:sales@procura.id?subject=Permintaan%20Paket%20Enterprise%20Procura">
                        Hubungi Sales <ExternalLink className="size-3.5" />
                      </a>
                    </Button>
                  ) : (
                    <Button
                      className="w-full"
                      variant={plan.code === "growth" ? "default" : "outline"}
                      disabled={checkout.isPending}
                      onClick={() => setPendingPlan(plan.code as Exclude<PlanCode, "enterprise">)}
                    >
                      {plan.code === "growth" ? "Upgrade ke Growth" : "Turun ke Starter"}
                    </Button>
                  )}
                </CardFooter>
              </Card>
            );
          })}
        </div>
      </section>

      {/* Riwayat Invoice */}
      <section aria-labelledby="invoices-heading" className="space-y-4">
        <div>
          <h2 id="invoices-heading" className="text-lg font-semibold tracking-tight">
            Riwayat Tagihan
          </h2>
          <p className="text-sm text-muted-foreground">Daftar invoice perubahan dan perpanjangan paket organisasi.</p>
        </div>

        <Card>
          <CardContent className="p-0">
            {invQ.isError ? (
              <div className="p-6">
                <ErrorState error={invQ.error} onRetry={() => void invQ.refetch()} />
              </div>
            ) : invoices.length === 0 ? (
              <EmptyState
                title="Belum ada tagihan"
                hint="Invoice akan muncul di sini saat organisasi melakukan upgrade ke paket berbayar."
              />
            ) : (
              <>
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>Nomor Invoice</TableHead>
                      <TableHead>Tanggal</TableHead>
                      <TableHead>Paket</TableHead>
                      <TableHead className="text-right">Nominal</TableHead>
                      <TableHead>Status</TableHead>
                      <TableHead className="text-right">Aksi</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {invoices.map((inv) => {
                      const meta = INVOICE_STATUS_META[inv.status] ?? INVOICE_STATUS_META.open;
                      return (
                        <TableRow key={inv.id}>
                          <TableCell className="font-mono text-xs font-medium">{inv.invoice_number}</TableCell>
                          <TableCell className="text-sm text-muted-foreground">{formatDate(inv.created_at)}</TableCell>
                          <TableCell className="capitalize">{inv.plan_code}</TableCell>
                          <TableCell className="text-right font-mono text-sm">{formatRupiah(inv.amount_idr)}</TableCell>
                          <TableCell>
                            <Badge variant="outline" className={cn("font-medium", meta.className)}>
                              {meta.label}
                            </Badge>
                          </TableCell>
                          <TableCell className="text-right">
                            <div className="inline-flex items-center justify-end gap-2">
                              {inv.payment_url && inv.status === "open" && (
                                <Button asChild variant="link" size="sm" className="h-auto p-0">
                                  <a href={inv.payment_url} target="_blank" rel="noreferrer">
                                    Bayar <ExternalLink className="size-3" />
                                  </a>
                                </Button>
                              )}
                              <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                className="h-7 px-2 text-xs"
                                onClick={() => onPrintInvoice(inv)}
                              >
                                <Printer className="size-3.5" /> Cetak
                              </Button>
                            </div>
                          </TableCell>
                        </TableRow>
                      );
                    })}
                  </TableBody>
                </Table>
                {(cursor || nextInvoiceCursor) && (
                  <div className="flex items-center justify-end gap-2 border-t p-3">
                    {cursor && (
                      <Button variant="outline" size="sm" onClick={() => setCursor(undefined)}>
                        Kembali ke awal
                      </Button>
                    )}
                    {nextInvoiceCursor && (
                      <Button variant="outline" size="sm" onClick={() => setCursor(nextInvoiceCursor)}>
                        Halaman berikutnya
                      </Button>
                    )}
                  </div>
                )}
              </>
            )}
          </CardContent>
        </Card>
      </section>

      <Dialog open={pendingPlan !== null} onOpenChange={(open) => !open && setPendingPlan(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{pendingPlan === "growth" ? "Upgrade ke Paket Growth?" : "Turun ke Paket Starter?"}</DialogTitle>
            <DialogDescription>
              {pendingPlan === "growth"
                ? "Organisasi Anda akan langsung mendapatkan kuota hingga 75 anggota, workflow override per departemen, RBAC kustom, dan notifikasi email."
                : "Data lama tetap aman dan dapat diakses, namun batas anggota menjadi 10 dan fitur lanjutan (workflow override, RBAC kustom, email SMTP) akan dinonaktifkan."}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" disabled={checkout.isPending} onClick={() => setPendingPlan(null)}>
              Batal
            </Button>
            <Button
              variant={pendingPlan === "starter" ? "destructive" : "default"}
              disabled={checkout.isPending}
              onClick={() => void onConfirmPlanChange()}
            >
              {pendingPlan === "growth" ? "Upgrade Sekarang" : "Turun ke Starter"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={confirmCancel} onOpenChange={setConfirmCancel}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Batalkan perpanjangan langganan?</DialogTitle>
            <DialogDescription>
              Paket saat ini tetap aktif hingga akhir periode berjalan, lalu organisasi akan otomatis turun ke paket Starter tanpa menghapus data.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" disabled={cancelSub.isPending} onClick={() => setConfirmCancel(false)}>
              Batal
            </Button>
            <Button variant="destructive" disabled={cancelSub.isPending} onClick={() => void onConfirmCancel()}>
              Ya, batalkan perpanjangan
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      </div>
    </div>
  );
}
