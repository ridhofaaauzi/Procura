import type { ReactNode } from "react";
import { AlertCircle, Inbox } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiError } from "@/lib/api";
import { PR_STATUS_LABEL } from "@/lib/format";
import { cn } from "@/lib/utils";

const STATUS_STYLE: Record<string, string> = {
  draft: "bg-slate-100 text-slate-700 border-slate-200",
  in_approval: "bg-amber-100 text-amber-800 border-amber-200",
  approved: "bg-emerald-100 text-emerald-800 border-emerald-200",
  rejected: "bg-red-100 text-red-800 border-red-200",
  cancelled: "bg-zinc-100 text-zinc-500 border-zinc-200",
  pending: "bg-slate-100 text-slate-700 border-slate-200",
  active: "bg-amber-100 text-amber-800 border-amber-200",
  skipped: "bg-zinc-100 text-zinc-500 border-zinc-200",
};

export function StatusBadge({ status, label }: { status: string; label?: string }) {
  return (
    <Badge variant="outline" className={cn("font-medium", STATUS_STYLE[status])}>
      {label ?? PR_STATUS_LABEL[status] ?? status}
    </Badge>
  );
}

export function PageHeader({ title, description, actions }: { title: string; description?: string; actions?: ReactNode }) {
  return (
    <div className="mb-6 flex flex-wrap items-start justify-between gap-3">
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
        {description && <p className="mt-1 text-sm text-muted-foreground">{description}</p>}
      </div>
      {actions && <div className="flex gap-2">{actions}</div>}
    </div>
  );
}

export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) return err.message;
  return "Terjadi kesalahan. Periksa koneksi Anda lalu coba lagi.";
}

// Judul mengikuti jenis kegagalan agar pengguna tahu apakah perlu mencoba lagi (jaringan/5xx),
// meminta akses (403), atau data memang tidak ada/sudah tidak dapat diakses (404).
export function errorTitle(error: unknown): string | null {
  if (!(error instanceof ApiError)) return null;
  if (error.status === 403) return "Anda tidak memiliki akses";
  if (error.status === 404) return "Data tidak ditemukan";
  if (error.status === 0 || error.status >= 500) return "Gagal memuat data";
  return null;
}

export function ErrorState({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  const title = errorTitle(error);
  const retryable = !(error instanceof ApiError) || error.status === 0 || error.status >= 500;
  return (
    <div role="alert" className="flex flex-col items-center gap-3 rounded-lg border border-dashed p-10 text-center">
      <AlertCircle className="size-8 text-destructive" />
      {title && <p className="font-medium">{title}</p>}
      {errorMessage(error).toLowerCase() !== title?.toLowerCase() && <p className="text-sm">{errorMessage(error)}</p>}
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

export function ListSkeleton({ rows = 5 }: { rows?: number }) {
  return (
    <div className="space-y-2" aria-busy="true" aria-label="Memuat">
      {Array.from({ length: rows }, (_, i) => (
        <Skeleton key={i} className="h-12 w-full" />
      ))}
    </div>
  );
}

export function FieldError({ message }: { message?: string }) {
  return message ? <p className="mt-1 text-sm text-destructive">{message}</p> : null;
}
