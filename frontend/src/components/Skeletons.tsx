import { Skeleton } from "@/components/ui/skeleton";

const WIDTHS = ["w-2/3", "w-3/4", "w-1/2", "w-5/6", "w-3/5"] as const;

// Skeleton untuk daftar ringkas di dalam kartu/dialog (notifikasi, lampiran, timeline, override).
export function ListSkeleton({ rows = 4 }: { rows?: number }) {
  return (
    <div className="divide-y rounded-xl border bg-card px-4 shadow-xs" aria-busy="true" aria-label="Memuat">
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="flex items-center justify-between gap-4 py-3.5">
          <div className="min-w-0 flex-1 space-y-2">
            <Skeleton className={`h-3.5 ${WIDTHS[i % WIDTHS.length]}`} />
            <Skeleton className="h-3 w-1/3" />
          </div>
          <Skeleton className="h-6 w-16 shrink-0 rounded-full" />
        </div>
      ))}
    </div>
  );
}

// Skeleton untuk halaman daftar bertabel (PR, PO, Vendor, Departemen, Budget, Anggota, Inbox).
export function TableSkeleton({ rows = 6, cols = 5 }: { rows?: number; cols?: number }) {
  return (
    <div className="overflow-hidden rounded-xl border bg-card shadow-xs" aria-busy="true" aria-label="Memuat">
      <div className="flex items-center gap-4 border-b bg-muted/40 px-4 py-3">
        {Array.from({ length: cols }, (_, c) => (
          <Skeleton key={c} className={c === 1 ? "h-3 flex-1 max-w-40" : "h-3 w-20"} />
        ))}
      </div>
      <div className="divide-y">
        {Array.from({ length: rows }, (_, r) => (
          <div key={r} className="flex items-center gap-4 px-4 py-3.5">
            <Skeleton className="h-3.5 w-24 shrink-0" />
            <div className="min-w-0 flex-1 space-y-1.5">
              <Skeleton className={`h-3.5 ${WIDTHS[r % WIDTHS.length]}`} />
            </div>
            {Array.from({ length: Math.max(0, cols - 3) }, (_, c) => (
              <Skeleton key={c} className="hidden h-3.5 w-24 shrink-0 sm:block" />
            ))}
            <Skeleton className="h-5 w-20 shrink-0 rounded-full" />
          </div>
        ))}
      </div>
    </div>
  );
}

// Skeleton untuk halaman detail (PR, PO, Departemen, Budget): breadcrumb + header + ringkasan + konten utama.
export function DetailSkeleton({ withSidebar = false }: { withSidebar?: boolean }) {
  return (
    <div className="space-y-6" aria-busy="true" aria-label="Memuat">
      <div className="space-y-2.5">
        <Skeleton className="h-3 w-36" />
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="space-y-2">
            <Skeleton className="h-7 w-64 sm:w-80" />
            <Skeleton className="h-3.5 w-48" />
          </div>
          <div className="flex gap-2">
            <Skeleton className="h-9 w-24 rounded-md" />
            <Skeleton className="h-9 w-28 rounded-md" />
          </div>
        </div>
      </div>

      <div className={withSidebar ? "grid gap-6 lg:grid-cols-3" : "space-y-6"}>
        <div className={withSidebar ? "space-y-6 lg:col-span-2" : "space-y-6"}>
          <div className="rounded-xl border bg-card p-6 shadow-xs">
            <div className="grid grid-cols-2 gap-4 md:grid-cols-4">
              {[0, 1, 2, 3].map((i) => (
                <div key={i} className="space-y-2">
                  <Skeleton className="h-3 w-20" />
                  <Skeleton className="h-5 w-28" />
                </div>
              ))}
            </div>
          </div>
          <TableSkeleton rows={3} cols={4} />
        </div>
        {withSidebar && (
          <div className="rounded-xl border bg-card p-5 shadow-xs space-y-4">
            <Skeleton className="h-4 w-28" />
            {[0, 1, 2].map((i) => (
              <div key={i} className="flex items-start gap-3">
                <Skeleton className="mt-1 size-2.5 shrink-0 rounded-full" />
                <div className="flex-1 space-y-1.5">
                  <Skeleton className="h-3.5 w-3/4" />
                  <Skeleton className="h-3 w-1/2" />
                </div>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

// Skeleton untuk halaman grid kartu (Role & Permission, Workflow).
export function CardGridSkeleton({ cards = 4 }: { cards?: number }) {
  return (
    <div className="grid gap-4 md:grid-cols-2" aria-busy="true" aria-label="Memuat">
      {Array.from({ length: cards }, (_, i) => (
        <div key={i} className="rounded-xl border bg-card p-5 shadow-xs space-y-4">
          <div className="flex items-start justify-between gap-3">
            <div className="space-y-2">
              <Skeleton className="h-4 w-36" />
              <Skeleton className="h-3 w-28" />
            </div>
            <Skeleton className="h-8 w-24 rounded-md" />
          </div>
          <div className="flex flex-wrap gap-1.5">
            <Skeleton className="h-5 w-20 rounded-full" />
            <Skeleton className="h-5 w-24 rounded-full" />
            <Skeleton className="h-5 w-16 rounded-full" />
            <Skeleton className="h-5 w-28 rounded-full" />
          </div>
        </div>
      ))}
    </div>
  );
}

// Skeleton untuk Dashboard (4 KPI cards + 2 kartu detail + 1 kartu budget).
export function DashboardSkeleton() {
  return (
    <div className="space-y-6" aria-busy="true" aria-label="Memuat">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-2">
          <Skeleton className="h-7 w-52" />
          <Skeleton className="h-3.5 w-64" />
        </div>
        <div className="flex gap-2">
          <Skeleton className="h-9 w-32 rounded-md" />
          <Skeleton className="h-9 w-24 rounded-md" />
        </div>
      </div>

      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        {[0, 1, 2, 3].map((i) => (
          <div key={i} className="flex items-start justify-between gap-3 rounded-xl border bg-card p-4 shadow-xs">
            <div className="flex-1 space-y-2">
              <Skeleton className="h-3 w-24" />
              <Skeleton className="h-7 w-28" />
              <Skeleton className="h-3 w-32" />
            </div>
            <Skeleton className="size-10 shrink-0 rounded-lg" />
          </div>
        ))}
      </div>

      <div className="grid gap-4 lg:grid-cols-2">
        {[0, 1].map((i) => (
          <div key={i} className="rounded-xl border bg-card p-5 shadow-xs space-y-4">
            <Skeleton className="h-4 w-44" />
            <div className="grid grid-cols-2 gap-3 xl:grid-cols-3">
              {[0, 1, 2, 3, 4, 5].map((j) => (
                <div key={j} className="rounded-lg border p-3 space-y-2">
                  <Skeleton className="h-2.5 w-16" />
                  <Skeleton className="h-6 w-12" />
                </div>
              ))}
            </div>
          </div>
        ))}
      </div>

      <div className="rounded-xl border bg-card p-5 shadow-xs space-y-4">
        <Skeleton className="h-4 w-48" />
        <div className="space-y-3">
          {[0, 1, 2].map((i) => (
            <div key={i} className="space-y-1.5">
              <div className="flex justify-between">
                <Skeleton className="h-3.5 w-36" />
                <Skeleton className="h-3.5 w-44" />
              </div>
              <Skeleton className="h-2.5 w-full rounded-full" />
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

// Fallback lazy-route di dalam Layout (sidebar tetap tampil stabil).
export function PageSkeleton() {
  return (
    <div className="space-y-6" aria-busy="true" aria-label="Memuat">
      <div className="space-y-2">
        <Skeleton className="h-7 w-48" />
        <Skeleton className="h-3.5 w-72" />
      </div>
      <div className="grid gap-4 md:grid-cols-2">
        <Skeleton className="h-36 w-full rounded-xl" />
        <Skeleton className="h-36 w-full rounded-xl" />
      </div>
      <Skeleton className="h-52 w-full rounded-xl" />
    </div>
  );
}

// Skeleton penuh untuk pemulihan sesi saat reload halaman (menyerupai Layout: sidebar + konten).
export function AppShellSkeleton() {
  return (
    <div className="flex min-h-screen bg-slate-50/70 dark:bg-background" aria-busy="true" aria-label="Memuat">
      <aside className="sticky top-0 hidden h-screen w-64 shrink-0 border-r bg-card md:flex md:flex-col">
        <div className="space-y-3 border-b px-4 py-4">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2.5">
              <Skeleton className="size-8 rounded-lg" />
              <Skeleton className="h-5 w-20" />
            </div>
            <Skeleton className="size-8 rounded-md" />
          </div>
          <Skeleton className="h-8 w-full rounded-md" />
        </div>
        <div className="flex-1 space-y-5 px-3 py-4">
          {[4, 2, 4].map((count, g) => (
            <div key={g} className="space-y-1.5">
              {g > 0 && <Skeleton className="mx-2.5 mb-2 h-2.5 w-20" />}
              {Array.from({ length: count }, (_, i) => (
                <div key={i} className="flex items-center gap-2.5 px-2.5 py-2">
                  <Skeleton className="size-4 shrink-0 rounded" />
                  <Skeleton className="h-3.5 w-28" />
                </div>
              ))}
            </div>
          ))}
        </div>
        <div className="space-y-3 border-t bg-muted/20 p-3.5">
          <div className="flex items-center gap-2.5">
            <Skeleton className="size-9 shrink-0 rounded-full" />
            <div className="flex-1 space-y-1.5">
              <Skeleton className="h-3.5 w-24" />
              <Skeleton className="h-3 w-16" />
            </div>
          </div>
          <Skeleton className="h-8 w-full rounded-md" />
        </div>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex items-center justify-between border-b bg-card px-3 py-2.5 md:hidden">
          <div className="flex items-center gap-2.5">
            <Skeleton className="size-8 rounded-md" />
            <Skeleton className="h-5 w-20" />
          </div>
          <Skeleton className="size-8 rounded-md" />
        </header>
        <main className="mx-auto w-full max-w-7xl min-w-0 flex-1 p-4 md:p-8">
          <PageSkeleton />
        </main>
      </div>
    </div>
  );
}
