import type { ReactNode } from "react";
import { Card, CardContent } from "@/components/ui/card";
import { StatusBadge } from "@/components/common";
import { formatDate, formatDateTime, formatRupiah } from "@/lib/format";
import type { PRDetail } from "@/lib/types";

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div>
      <dt className="text-xs uppercase tracking-wide text-muted-foreground">{label}</dt>
      <dd className="mt-0.5 text-sm">{children}</dd>
    </div>
  );
}

export function PRSummary({ pr }: { pr: PRDetail }) {
  return (
    <Card>
      <CardContent className="pt-6">
        <dl className="grid grid-cols-2 gap-4 md:grid-cols-3">
          <Field label="Status">
            <StatusBadge status={pr.status} />
          </Field>
          <Field label="Departemen">{pr.department_name}</Field>
          <Field label="Pemohon">{pr.requester_name}</Field>
          <Field label="Dibutuhkan">{formatDate(pr.revision.needed_by)}</Field>
          <Field label="Diajukan">{formatDateTime(pr.submitted_at)}</Field>
          <Field label="Total">
            <span className="font-semibold tabular-nums">{formatRupiah(pr.revision.total_amount)}</span>
          </Field>
        </dl>
        {pr.revision.justification && (
          <div className="mt-4 border-t pt-4">
            <Field label="Justifikasi">
              <p className="whitespace-pre-wrap">{pr.revision.justification}</p>
            </Field>
          </div>
        )}
      </CardContent>
    </Card>
  );
}
