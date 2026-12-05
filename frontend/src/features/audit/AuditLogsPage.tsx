import { useState } from "react";
import { RotateCcw, ScrollText } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EmptyState, ErrorState, PageHeader } from "@/components/common";
import { ExportButton } from "@/components/ExportButton";
import { OptionSelect } from "@/components/OptionSelect";
import { TableSkeleton } from "@/components/Skeletons";
import { useDebouncedValue } from "@/hooks/useDebouncedValue";
import { formatDateTime } from "@/lib/format";
import { useAuditLogs } from "./queries";

const ENTITY_OPTIONS = [
  { value: "", label: "Semua entitas" },
  { value: "purchase_request", label: "Purchase Request" },
  { value: "purchase_order", label: "Purchase Order" },
  { value: "goods_receipt", label: "Penerimaan Barang (GRN)" },
  { value: "quotation", label: "Quotation" },
  { value: "budget", label: "Budget" },
  { value: "workflow", label: "Workflow" },
  { value: "department", label: "Departemen" },
  { value: "vendor", label: "Vendor" },
  { value: "role", label: "Role" },
  { value: "membership", label: "Anggota" },
  { value: "invitation", label: "Undangan" },
  { value: "attachment", label: "Lampiran" },
  { value: "subscription", label: "Langganan" },
  { value: "subscription_invoice", label: "Invoice Langganan" },
];

function summarizeMetadata(md: Record<string, unknown> | null | undefined): string {
  if (!md) return "-";
  const entries = Object.entries(md).filter(([, v]) => v !== null && v !== undefined && v !== "");
  if (entries.length === 0) return "-";
  return entries
    .slice(0, 4)
    .map(([k, v]) => `${k}: ${typeof v === "object" ? JSON.stringify(v) : String(v)}`)
    .join(" · ");
}

function toFromRFC3339(dateStr: string): string | undefined {
  if (!dateStr) return undefined;
  return `${dateStr}T00:00:00Z`;
}

function toToRFC3339(dateStr: string): string | undefined {
  if (!dateStr) return undefined;
  const d = new Date(`${dateStr}T00:00:00Z`);
  if (Number.isNaN(d.getTime())) return undefined;
  d.setUTCDate(d.getUTCDate() + 1);
  return d.toISOString();
}

export function AuditLogsPage() {
  const [entityType, setEntityType] = useState("");
  const [actionInput, setActionInput] = useState("");
  const [fromDate, setFromDate] = useState("");
  const [toDate, setToDate] = useState("");
  const [cursor, setCursor] = useState<string | undefined>(undefined);

  const debouncedAction = useDebouncedValue(actionInput.trim(), 300);

  const q = useAuditLogs({
    entity_type: entityType,
    action: debouncedAction,
    from: toFromRFC3339(fromDate),
    to: toToRFC3339(toDate),
    cursor,
  });

  const hasFilter = Boolean(entityType || actionInput || fromDate || toDate);

  function resetFilters() {
    setEntityType("");
    setActionInput("");
    setFromDate("");
    setToDate("");
    setCursor(undefined);
  }

  const items = q.data?.items ?? [];
  const nextCursor = q.data?.next_cursor;

  return (
    <div className="space-y-6">
      <PageHeader
        title="Audit Log"
        description="Rekam jejak append-only seluruh aktivitas penting di organisasi (PR, Approval, PO, GRN, Budget, RBAC, dan Langganan)."
        actions={
          <ExportButton
            path="/audit-logs/export.csv"
            query={{
              entity_type: entityType,
              action: debouncedAction,
              from: toFromRFC3339(fromDate),
              to: toToRFC3339(toDate),
            }}
            fallbackName="audit-logs.csv"
          />
        }
      />

      <Card>
        <CardContent className="pt-6">
          <div className="flex flex-wrap items-end gap-3">
            <div className="w-48">
              <label htmlFor="audit-entity" className="mb-1 block text-xs font-medium text-muted-foreground">
                Entitas
              </label>
              <OptionSelect
                id="audit-entity"
                ariaLabel="Filter entitas"
                value={entityType}
                onChange={(v) => {
                  setEntityType(v);
                  setCursor(undefined);
                }}
                options={ENTITY_OPTIONS}
              />
            </div>

            <div className="w-56">
              <label htmlFor="audit-action" className="mb-1 block text-xs font-medium text-muted-foreground">
                Kode Aksi
              </label>
              <Input
                id="audit-action"
                value={actionInput}
                onChange={(e) => {
                  setActionInput(e.target.value);
                  setCursor(undefined);
                }}
                placeholder="Mis. pr.approve, po.issue"
              />
            </div>

            <div className="w-40">
              <label htmlFor="audit-from" className="mb-1 block text-xs font-medium text-muted-foreground">
                Dari Tanggal
              </label>
              <Input
                id="audit-from"
                type="date"
                value={fromDate}
                onChange={(e) => {
                  setFromDate(e.target.value);
                  setCursor(undefined);
                }}
              />
            </div>

            <div className="w-40">
              <label htmlFor="audit-to" className="mb-1 block text-xs font-medium text-muted-foreground">
                Sampai Tanggal
              </label>
              <Input
                id="audit-to"
                type="date"
                value={toDate}
                onChange={(e) => {
                  setToDate(e.target.value);
                  setCursor(undefined);
                }}
              />
            </div>

            {hasFilter && (
              <Button type="button" variant="outline" size="sm" onClick={resetFilters}>
                <RotateCcw className="size-3.5" /> Reset
              </Button>
            )}
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardContent className="p-0">
          {q.isPending ? (
            <div className="p-6">
              <TableSkeleton rows={6} cols={5} />
            </div>
          ) : q.isError ? (
            <div className="p-6">
              <ErrorState error={q.error} onRetry={() => void q.refetch()} />
            </div>
          ) : items.length === 0 ? (
            <EmptyState
              title="Belum ada catatan audit"
              hint={hasFilter ? "Coba ubah atau reset filter yang aktif." : "Aktivitas organisasi akan tercatat otomatis di sini."}
            />
          ) : (
            <>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Waktu</TableHead>
                    <TableHead>Pelaku</TableHead>
                    <TableHead>Aksi</TableHead>
                    <TableHead>Entitas</TableHead>
                    <TableHead>Detail</TableHead>
                    <TableHead>IP</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {items.map((log) => (
                    <TableRow key={log.id}>
                      <TableCell className="whitespace-nowrap text-xs text-muted-foreground">
                        {formatDateTime(log.created_at)}
                      </TableCell>
                      <TableCell className="text-sm font-medium">
                        {log.actor_name ?? (
                          <span className="inline-flex items-center gap-1 text-xs text-muted-foreground">
                            <ScrollText className="size-3" /> Sistem
                          </span>
                        )}
                      </TableCell>
                      <TableCell>
                        <Badge variant="outline" className="font-mono text-[11px]">
                          {log.action}
                        </Badge>
                      </TableCell>
                      <TableCell className="text-xs">
                        <div className="font-medium">{log.entity_type}</div>
                        {log.entity_id && (
                          <div className="font-mono text-[11px] text-muted-foreground" title={log.entity_id}>
                            {log.entity_id.slice(0, 8)}…
                          </div>
                        )}
                      </TableCell>
                      <TableCell className="max-w-xs truncate text-xs text-muted-foreground" title={summarizeMetadata(log.metadata)}>
                        {summarizeMetadata(log.metadata)}
                      </TableCell>
                      <TableCell className="font-mono text-xs text-muted-foreground">{log.ip ?? "-"}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
              {(cursor || nextCursor) && (
                <div className="flex items-center justify-end gap-2 border-t p-3">
                  {cursor && (
                    <Button variant="outline" size="sm" onClick={() => setCursor(undefined)}>
                      Kembali ke awal
                    </Button>
                  )}
                  {nextCursor && (
                    <Button variant="outline" size="sm" onClick={() => setCursor(nextCursor)}>
                      Halaman berikutnya
                    </Button>
                  )}
                </div>
              )}
            </>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
