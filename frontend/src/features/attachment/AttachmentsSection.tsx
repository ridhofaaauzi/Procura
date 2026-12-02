import { useRef, useState } from "react";
import { Download, Paperclip, Trash2, Upload } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { ErrorState, ListSkeleton, errorMessage } from "@/components/common";
import { downloadFile } from "@/lib/api";
import { formatDateTime } from "@/lib/format";
import type { AttachmentEntityType, AttachmentItem } from "@/lib/types";
import { useAttachments, useDeleteAttachment, useUploadAttachment } from "./queries";

const MAX_FILE_BYTES = 10 * 1024 * 1024;
const MAX_FILES = 10;

function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}

interface Props {
  entityType: AttachmentEntityType;
  entityId: string;
  canEdit: boolean;
  compact?: boolean;
}

export function AttachmentsSection({ entityType, entityId, canEdit, compact = false }: Props) {
  const inputRef = useRef<HTMLInputElement>(null);
  const [downloadingId, setDownloadingId] = useState<string | null>(null);
  const list = useAttachments(entityType, entityId, true);
  const upload = useUploadAttachment(entityType, entityId);
  const remove = useDeleteAttachment(entityType, entityId);
  const items = list.data?.items ?? [];

  async function onPick(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file) return;
    if (file.size > MAX_FILE_BYTES) {
      toast.error("Ukuran berkas melebihi batas maksimal 10 MB");
      return;
    }
    try {
      const saved = await upload.mutateAsync(file);
      toast.success(`Lampiran ${saved.file_name} diunggah`);
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  async function onDownload(att: AttachmentItem) {
    if (downloadingId) return;
    setDownloadingId(att.id);
    try {
      await downloadFile(`/attachments/${att.id}/download`, undefined, att.file_name);
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setDownloadingId(null);
    }
  }

  async function onDelete(att: AttachmentItem) {
    try {
      await remove.mutateAsync(att.id);
      toast.success(`Lampiran ${att.file_name} dihapus`);
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  const uploadControl = canEdit && (
    <>
      <input
        ref={inputRef}
        type="file"
        accept=".pdf,.jpg,.jpeg,.png,application/pdf,image/jpeg,image/png"
        className="hidden"
        aria-label="Pilih berkas lampiran"
        onChange={onPick}
      />
      <Button
        type="button"
        size="sm"
        variant="outline"
        disabled={upload.isPending || items.length >= MAX_FILES}
        onClick={() => inputRef.current?.click()}
      >
        <Upload className="size-4" /> {upload.isPending ? "Mengunggah..." : "Unggah lampiran"}
      </Button>
    </>
  );

  const body = (
    <>
      {list.isPending ? (
        <ListSkeleton rows={2} />
      ) : list.isError ? (
        <ErrorState error={list.error} onRetry={() => list.refetch()} />
      ) : items.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          Belum ada lampiran.
          {canEdit && " Format: PDF, JPG, atau PNG (maks. 10 MB/berkas, maks. 10 berkas)."}
        </p>
      ) : (
        <ul className="divide-y text-sm">
          {items.map((att) => (
            <li key={att.id} className="flex flex-wrap items-center justify-between gap-2 py-2">
              <div className="min-w-0">
                <p className="truncate font-medium">{att.file_name}</p>
                <p className="text-xs text-muted-foreground">
                  {formatBytes(att.size_bytes)} · {att.uploader_name} · {formatDateTime(att.created_at)}
                </p>
              </div>
              <div className="flex items-center gap-1">
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  disabled={downloadingId === att.id}
                  onClick={() => onDownload(att)}
                >
                  <Download className="size-4" /> Unduh
                </Button>
                {canEdit && (
                  <Button
                    type="button"
                    size="sm"
                    variant="ghost"
                    aria-label={`Hapus ${att.file_name}`}
                    disabled={remove.isPending}
                    onClick={() => onDelete(att)}
                  >
                    <Trash2 className="size-4" />
                  </Button>
                )}
              </div>
            </li>
          ))}
        </ul>
      )}
      {canEdit && items.length > 0 && (
        <p className="mt-2 text-xs text-muted-foreground">
          {items.length}/{MAX_FILES} berkas · PDF, JPG, atau PNG (maks. 10 MB/berkas).
        </p>
      )}
    </>
  );

  if (compact) {
    return (
      <div className="mt-3 border-t pt-3">
        <div className="mb-2 flex items-center justify-between gap-2">
          <span className="inline-flex items-center gap-1.5 text-xs font-medium uppercase tracking-wide text-muted-foreground">
            <Paperclip className="size-3.5" /> Lampiran ({items.length})
          </span>
          {uploadControl}
        </div>
        {body}
      </div>
    );
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <Paperclip className="size-4" /> Lampiran ({items.length})
        </CardTitle>
        {uploadControl && <CardAction>{uploadControl}</CardAction>}
      </CardHeader>
      <CardContent>{body}</CardContent>
    </Card>
  );
}
