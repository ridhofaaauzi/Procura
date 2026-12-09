import { ErrorState } from "@/components/Feedback";
import { formatDateTime } from "@/lib/format";
import { useAdminAuditLogs } from "./queries";

export function AuditLogsPage() {
  const { data, isLoading, isError, error, refetch } = useAdminAuditLogs();

  const items = data?.items ?? [];

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-foreground">Audit Log Operator</h1>
        <p className="mt-1 text-sm text-muted-foreground">Rekam jejak append-only seluruh aksi superadmin lintas organisasi.</p>
      </div>

      {isError ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : (
        <div className="overflow-x-auto rounded-xl border border-border bg-card shadow-xs">
        <table className="w-full text-left text-sm">
          <thead className="border-b border-border bg-muted/50 text-xs uppercase text-muted-foreground">
            <tr>
              <th className="px-4 py-3">Waktu</th>
              <th className="px-4 py-3">Operator</th>
              <th className="px-4 py-3">Aksi</th>
              <th className="px-4 py-3">Target Organisasi</th>
              <th className="px-4 py-3">IP</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {isLoading ? (
              <tr>
                <td colSpan={5} className="px-4 py-6 text-center text-slate-500">
                  Memuat audit log...
                </td>
              </tr>
            ) : items.length === 0 ? (
              <tr>
                <td colSpan={5} className="px-4 py-6 text-center text-slate-500">
                  Belum ada catatan audit.
                </td>
              </tr>
            ) : (
              items.map((log) => (
                <tr key={log.id}>
                  <td className="px-4 py-3 text-xs text-slate-500">{formatDateTime(log.created_at)}</td>
                  <td className="px-4 py-3">
                    <div className="text-xs font-medium">{log.admin_name ?? "-"}</div>
                    <div className="text-[11px] text-slate-400">{log.admin_email ?? "-"}</div>
                  </td>
                  <td className="px-4 py-3 font-mono text-xs">{log.action}</td>
                  <td className="px-4 py-3 text-xs">{log.target_organization_name ?? "-"}</td>
                  <td className="px-4 py-3 font-mono text-xs text-slate-500">{log.ip_address ?? "-"}</td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
      )}
    </div>
  );
}
