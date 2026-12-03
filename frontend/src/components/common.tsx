import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import { AlertCircle, ChevronRight, Inbox } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ApiError } from "@/lib/api";
import { PR_STATUS_LABEL } from "@/lib/format";
import { cn } from "@/lib/utils";

const STATUS_STYLE: Record<string, string> = {
  draft: "bg-slate-100 text-slate-700 border-slate-200 dark:bg-slate-800/70 dark:text-slate-300 dark:border-slate-700",
  in_approval: "bg-amber-50 text-amber-800 border-amber-200 dark:bg-amber-950/60 dark:text-amber-300 dark:border-amber-800",
  approved: "bg-emerald-50 text-emerald-800 border-emerald-200 dark:bg-emerald-950/60 dark:text-emerald-300 dark:border-emerald-800",
  rejected: "bg-red-50 text-red-800 border-red-200 dark:bg-red-950/60 dark:text-red-300 dark:border-red-800",
  cancelled: "bg-zinc-100 text-zinc-500 border-zinc-200 dark:bg-zinc-800/60 dark:text-zinc-400 dark:border-zinc-700",
  pending: "bg-slate-100 text-slate-700 border-slate-200 dark:bg-slate-800/70 dark:text-slate-300 dark:border-slate-700",
  active: "bg-amber-50 text-amber-800 border-amber-200 dark:bg-amber-950/60 dark:text-amber-300 dark:border-amber-800",
  skipped: "bg-zinc-100 text-zinc-500 border-zinc-200 dark:bg-zinc-800/60 dark:text-zinc-400 dark:border-zinc-700",
};

const STATUS_DOT: Record<string, string> = {
  draft: "bg-slate-400",
  in_approval: "bg-amber-500",
  approved: "bg-emerald-500",
  rejected: "bg-red-500",
  cancelled: "bg-zinc-400",
  pending: "bg-slate-400",
  active: "bg-amber-500",
  skipped: "bg-zinc-400",
};

export function StatusBadge({ status, label }: { status: string; label?: string }) {
  return (
    <Badge variant="outline" className={cn("gap-1.5 font-medium", STATUS_STYLE[status])}>
      <span className={cn("size-1.5 rounded-full", STATUS_DOT[status] ?? "bg-current")} aria-hidden="true" />
      {label ?? PR_STATUS_LABEL[status] ?? status}
    </Badge>
  );
}

export interface BreadcrumbItem {
  label: string;
  to?: string;
}

export function PageHeader({
  title,
  description,
  actions,
  breadcrumbs,
}: {
  title: string;
  description?: string;
  actions?: ReactNode;
  breadcrumbs?: readonly BreadcrumbItem[];
}) {
  return (
    <div className="mb-6 space-y-2">
      {breadcrumbs && breadcrumbs.length > 0 && (
        <nav aria-label="Breadcrumb" className="flex flex-wrap items-center gap-1 text-xs text-muted-foreground">
          {breadcrumbs.map((b, i) => (
            <span key={`${b.label}-${i}`} className="inline-flex items-center gap-1">
              {i > 0 && <ChevronRight className="size-3.5 text-muted-foreground/60" aria-hidden="true" />}
              {b.to ? (
                <Link to={b.to} className="transition-colors hover:text-foreground hover:underline">
                  {b.label}
                </Link>
              ) : (
                <span className="font-medium text-foreground/80">{b.label}</span>
              )}
            </span>
          ))}
        </nav>
      )}
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">{title}</h1>
          {description && <p className="mt-1 text-sm text-muted-foreground">{description}</p>}
        </div>
        {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
      </div>
    </div>
  );
}

export function isPlanError(err: unknown): boolean {
  return err instanceof ApiError && (err.code === "plan_limit_exceeded" || err.code === "plan_feature_unavailable");
}

export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.code === "plan_limit_exceeded") {
      return err.message || "Kuota anggota paket Anda telah penuh. Silakan upgrade paket di halaman Langganan.";
    }
    if (err.code === "plan_feature_unavailable") {
      return err.message || "Fitur ini tersedia pada paket Growth atau Enterprise. Silakan upgrade di halaman Langganan.";
    }
    return err.message;
  }
  return "Terjadi kesalahan. Periksa koneksi Anda lalu coba lagi.";
}

// Judul mengikuti jenis kegagalan agar pengguna tahu apakah perlu mencoba lagi (jaringan/5xx),
// meminta akses (403), atau data memang tidak ada/sudah tidak dapat diakses (404).
export function errorTitle(error: unknown): string | null {
  if (!(error instanceof ApiError)) return null;
  if (error.code === "plan_limit_exceeded") return "Kuota paket tercapai";
  if (error.code === "plan_feature_unavailable") return "Fitur memerlukan paket lebih tinggi";
  if (error.status === 403) return "Anda tidak memiliki akses";
  if (error.status === 404) return "Data tidak ditemukan";
  if (error.status === 0 || error.status >= 500) return "Gagal memuat data";
  return null;
}

export function ErrorState({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  const title = errorTitle(error);
  const retryable = !(error instanceof ApiError) || error.status === 0 || error.status >= 500;
  const planErr = isPlanError(error);
  return (
    <div role="alert" className="flex flex-col items-center gap-3 rounded-lg border border-dashed p-10 text-center">
      <AlertCircle className="size-8 text-destructive" />
      {title && <p className="font-medium">{title}</p>}
      {errorMessage(error).toLowerCase() !== title?.toLowerCase() && <p className="text-sm">{errorMessage(error)}</p>}
      {planErr && (
        <Button asChild size="sm">
          <Link to="/billing">Lihat Pilihan Paket</Link>
        </Button>
      )}
      {onRetry && retryable && (
        <Button variant="outline" size="sm" onClick={onRetry}>
          Coba lagi
        </Button>
      )}
    </div>
  );
}

export function EmptyState({ title, hint, action }: { title: string; hint?: string; action?: ReactNode }) {
  return (
    <div className="flex flex-col items-center gap-2 rounded-lg border border-dashed p-10 text-center">
      <Inbox className="size-8 text-muted-foreground" />
      <p className="font-medium">{title}</p>
      {hint && <p className="text-sm text-muted-foreground">{hint}</p>}
      {action}
    </div>
  );
}

export {
  AppShellSkeleton,
  CardGridSkeleton,
  DashboardSkeleton,
  DetailSkeleton,
  ListSkeleton,
  PageSkeleton,
  TableSkeleton,
} from "@/components/Skeletons";

export function FieldError({ message }: { message?: string }) {
  return message ? <p className="mt-1 text-sm text-destructive">{message}</p> : null;
}
