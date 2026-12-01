import { StatusBadge } from "@/components/common";

export const PO_STATUS_LABEL: Record<string, string> = { draft: "Draft", issued: "Terbit", cancelled: "Dibatalkan" };
const STYLE: Record<string, string> = { draft: "draft", issued: "approved", cancelled: "cancelled" };

export function POStatusBadge({ status }: { status: string }) {
  return <StatusBadge status={STYLE[status] ?? status} label={PO_STATUS_LABEL[status] ?? status} />;
}
