import { AlertCircle } from "lucide-react";
import { errorMessage } from "@/lib/format";

export function ErrorState({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  return (
    <div role="alert" className="flex flex-col items-center gap-3 rounded-xl border border-dashed border-red-200 bg-white p-8 text-center">
      <AlertCircle className="size-7 text-red-500" />
      <p className="text-sm font-medium text-slate-800">{errorMessage(error)}</p>
      {onRetry && (
        <button
          type="button"
          onClick={onRetry}
          className="rounded-lg border border-slate-300 px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
        >
          Coba lagi
        </button>
      )}
    </div>
  );
}

export function PageLoader() {
  return (
    <div className="space-y-4 animate-pulse" aria-label="Memuat halaman">
      <div className="h-7 w-56 rounded-lg bg-slate-200" />
      <div className="h-4 w-80 rounded bg-slate-200/80" />
      <div className="h-48 rounded-xl bg-slate-200/60" />
    </div>
  );
}
