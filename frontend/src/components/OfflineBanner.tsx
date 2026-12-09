import { useEffect, useRef, useSyncExternalStore } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { WifiOff } from "lucide-react";
import { toast } from "sonner";

function subscribe(cb: () => void) {
  window.addEventListener("online", cb);
  window.addEventListener("offline", cb);
  return () => {
    window.removeEventListener("online", cb);
    window.removeEventListener("offline", cb);
  };
}

function getSnapshot() {
  return typeof navigator === "undefined" ? true : navigator.onLine;
}

export function OfflineBanner() {
  const online = useSyncExternalStore(subscribe, getSnapshot, () => true);
  const wasOffline = useRef(false);
  const qc = useQueryClient();

  useEffect(() => {
    if (!online) {
      wasOffline.current = true;
      return;
    }
    if (wasOffline.current) {
      wasOffline.current = false;
      toast.success("Koneksi internet kembali tersambung.");
      void qc.invalidateQueries();
    }
  }, [online, qc]);

  if (online) return null;

  return (
    <div
      role="status"
      aria-live="polite"
      className="mb-4 flex items-center gap-2.5 rounded-lg border border-red-300 bg-red-50 px-4 py-2.5 text-sm text-red-900 dark:border-red-900/80 dark:bg-red-950/60 dark:text-red-200 print:hidden"
    >
      <WifiOff className="size-4 shrink-0" aria-hidden="true" />
      <span>
        <strong>Anda sedang offline.</strong> Periksa koneksi internet Anda — data terbaru dan penyimpanan akan dilanjutkan saat koneksi kembali.
      </span>
    </div>
  );
}
