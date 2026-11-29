import { useState, type ReactNode } from "react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { errorMessage } from "@/components/common";

interface Props {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description: ReactNode;
  confirmLabel: string;
  destructive?: boolean;
  // reasonLabel: tampilkan kolom alasan/komentar; reasonRequired: wajib diisi sebelum konfirmasi.
  reasonLabel?: string;
  reasonRequired?: boolean;
  onConfirm: (reason: string) => Promise<unknown>;
}

// Konfirmasi aksi penting (submit, approve, reject, cancel) dengan alasan opsional/wajib dan error yang terlihat.
export function ReasonDialog(p: Props) {
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const blocked = busy || (p.reasonRequired === true && reason.trim() === "");

  async function confirm() {
    setBusy(true);
    setError(null);
    try {
      await p.onConfirm(reason.trim());
      setReason("");
      p.onOpenChange(false);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog
      open={p.open}
      onOpenChange={(o) => {
        if (!busy) {
          setError(null);
          p.onOpenChange(o);
        }
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{p.title}</DialogTitle>
          <DialogDescription>{p.description}</DialogDescription>
        </DialogHeader>
        {p.reasonLabel && (
          <div className="space-y-2">
            <Label htmlFor="reason">
              {p.reasonLabel}
              {p.reasonRequired ? "" : " (opsional)"}
            </Label>
            <Textarea id="reason" value={reason} onChange={(e) => setReason(e.target.value)} />
          </div>
        )}
        {error && (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        )}
        <DialogFooter>
          <Button variant="outline" onClick={() => p.onOpenChange(false)} disabled={busy}>
            Batal
          </Button>
          <Button variant={p.destructive ? "destructive" : "default"} onClick={confirm} disabled={blocked}>
            {busy ? "Memproses..." : p.confirmLabel}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
