import { useState } from "react";
import { Download } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { downloadFile, type RequestOptions } from "@/lib/api";
import { errorMessage } from "@/components/common";

interface Props {
  // Endpoint export di backend (path setelah /api/v1), mis. "/purchase-requests/export.csv".
  path: string;
  // Filter yang sedang aktif di layar; export memakai filter dan hak baca yang sama dengan daftar.
  query?: RequestOptions["query"];
  fallbackName: string;
  label?: string;
}

// Unduh CSV. Satu unduhan pada satu waktu; kegagalan (mis. 422 export_too_large, 403) tampil sebagai toast yang dapat ditindaklanjuti.
export function ExportButton({ path, query, fallbackName, label = "Export CSV" }: Props) {
  const [busy, setBusy] = useState(false);

  async function run() {
    if (busy) return;
    setBusy(true);
    try {
      const name = await downloadFile(path, query, fallbackName);
      toast.success(`Berkas ${name} diunduh`);
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Button variant="outline" onClick={run} disabled={busy}>
      <Download className="size-4" /> {busy ? "Menyiapkan..." : label}
    </Button>
  );
}
