import { Ban, Check, Clock, X } from "lucide-react";
import { cn } from "@/lib/utils";

const STEPS = [
  { key: "draft", label: "Draft" },
  { key: "in_approval", label: "Dalam Approval" },
  { key: "approved", label: "Disetujui" },
] as const;

export function PRStatusStepper({ status }: { status: string }) {
  if (status === "cancelled") {
    return (
      <div className="mb-6 flex items-center gap-2.5 rounded-xl border border-zinc-200 bg-zinc-50 px-4 py-3 text-sm text-zinc-700 dark:border-zinc-800 dark:bg-zinc-900/60 dark:text-zinc-300">
        <Ban className="size-4 shrink-0 text-zinc-500" aria-hidden="true" />
        <span>
          <strong>PR Dibatalkan.</strong> Dokumen ini sudah ditutup dan tidak dapat diajukan kembali.
        </span>
      </div>
    );
  }

  const activeIdx = status === "draft" ? 0 : status === "in_approval" || status === "rejected" ? 1 : 2;
  const rejected = status === "rejected";

  return (
    <div className="mb-6 rounded-xl border bg-card px-4 py-3.5 shadow-xs">
      <ol className="flex items-center justify-between gap-2" aria-label="Tahap Purchase Request">
        {STEPS.map((step, i) => {
          const done = i < activeIdx || (status === "approved" && i === 2);
          const current = i === activeIdx && status !== "approved";
          const isRejectedStep = rejected && i === 1;
          return (
            <li key={step.key} className={cn("flex items-center gap-2", i < STEPS.length - 1 && "flex-1")}>
              <span
                className={cn(
                  "flex size-7 shrink-0 items-center justify-center rounded-full border text-xs font-semibold transition-colors",
                  isRejectedStep
                    ? "border-red-300 bg-red-50 text-red-700"
                    : done
                      ? "border-emerald-500 bg-emerald-500 text-white"
                      : current
                        ? "border-primary bg-primary/10 text-primary"
                        : "border-border bg-muted text-muted-foreground",
                )}
              >
                {isRejectedStep ? (
                  <X className="size-3.5" aria-hidden="true" />
                ) : done ? (
                  <Check className="size-3.5" aria-hidden="true" />
                ) : current && status === "in_approval" ? (
                  <Clock className="size-3.5" aria-hidden="true" />
                ) : (
                  i + 1
                )}
              </span>
              <span
                className={cn(
                  "text-xs font-medium sm:text-sm",
                  isRejectedStep
                    ? "text-red-700"
                    : done || current
                      ? "text-foreground"
                      : "text-muted-foreground",
                )}
              >
                {isRejectedStep ? "Ditolak" : step.label}
              </span>
              {i < STEPS.length - 1 && (
                <div
                  className={cn(
                    "mx-2 hidden h-0.5 flex-1 rounded-full sm:block",
                    i < activeIdx ? (rejected ? "bg-red-200" : "bg-emerald-500") : "bg-border",
                  )}
                  aria-hidden="true"
                />
              )}
            </li>
          );
        })}
      </ol>
      {rejected && (
        <p className="mt-2 text-xs text-red-700">
          PR ditolak pada tahap approval. Pemohon dapat membuat revisi baru untuk mengajukan ulang.
        </p>
      )}
    </div>
  );
}
