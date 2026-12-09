import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { KeyRound, ShieldCheck } from "lucide-react";
import { toast } from "sonner";
import { ErrorState, PageLoader } from "@/components/Feedback";
import { adminApi } from "@/lib/api";
import { errorMessage, formatDateTime } from "@/lib/format";

interface MFAStatus {
  enabled: boolean;
  enabled_at: string | null;
  recovery_codes_remaining: number;
}

interface MFASetup {
  secret: string;
  otpauth_uri: string;
}

export function SecurityPage() {
  const qc = useQueryClient();
  const [setupData, setSetupData] = useState<MFASetup | null>(null);
  const [enableCode, setEnableCode] = useState("");
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
  const [disablePw, setDisablePw] = useState("");
  const [disableCode, setDisableCode] = useState("");

  const mfaQ = useQuery({
    queryKey: ["admin", "mfa"],
    queryFn: () => adminApi<MFAStatus>("/mfa"),
  });

  const setupMut = useMutation({
    mutationFn: () => adminApi<MFASetup>("/mfa/setup", { method: "POST" }),
    onSuccess: (data) => setSetupData(data),
    onError: (err) => toast.error(errorMessage(err)),
  });

  const enableMut = useMutation({
    mutationFn: (code: string) => adminApi<{ enabled: boolean; recovery_codes: string[] }>("/mfa/enable", { method: "POST", body: { code } }),
    onSuccess: (res) => {
      setRecoveryCodes(res.recovery_codes);
      setSetupData(null);
      setEnableCode("");
      void qc.invalidateQueries({ queryKey: ["admin", "mfa"] });
      toast.success("MFA Operator aktif. Simpan recovery code di tempat aman.");
    },
    onError: (err) => toast.error(errorMessage(err)),
  });

  const disableMut = useMutation({
    mutationFn: (body: { password: string; code: string }) => adminApi("/mfa/disable", { method: "POST", body }),
    onSuccess: () => {
      setDisablePw("");
      setDisableCode("");
      setRecoveryCodes(null);
      void qc.invalidateQueries({ queryKey: ["admin", "mfa"] });
      toast.success("MFA Operator dinonaktifkan.");
    },
    onError: (err) => toast.error(errorMessage(err)),
  });

  if (mfaQ.isLoading) return <PageLoader />;
  if (mfaQ.isError || !mfaQ.data) return <ErrorState error={mfaQ.error} onRetry={() => void mfaQ.refetch()} />;

  const enabled = mfaQ.data.enabled;

  function onEnable(e: FormEvent) {
    e.preventDefault();
    enableMut.mutate(enableCode.trim());
  }

  function onDisable(e: FormEvent) {
    e.preventDefault();
    disableMut.mutate({ password: disablePw, code: disableCode.trim() });
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-foreground">Keamanan & MFA Operator</h1>
        <p className="mt-1 text-sm text-muted-foreground">
          Aktifkan autentikasi dua faktor (TOTP) untuk melindungi akses superadmin lintas organisasi.
        </p>
      </div>

      <div className="rounded-xl border border-border bg-card p-6 shadow-xs space-y-4">
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <ShieldCheck className="size-5 text-primary" />
            <h2 className="text-base font-semibold">Autentikasi Dua Faktor (TOTP)</h2>
          </div>
          <span
            className={`rounded-full px-2.5 py-0.5 text-xs font-semibold ${
              enabled ? "bg-emerald-50 text-emerald-700" : "bg-amber-50 text-amber-800"
            }`}
          >
            {enabled ? "Aktif" : "Belum Aktif"}
          </span>
        </div>

        {recoveryCodes && (
          <div className="rounded-lg border border-amber-300 bg-amber-50 p-4 text-xs text-amber-950">
            <p className="font-semibold">Simpan Recovery Code Anda (hanya ditampilkan sekali):</p>
            <div className="mt-2 grid grid-cols-2 gap-2 font-mono sm:grid-cols-4">
              {recoveryCodes.map((c) => (
                <code key={c} className="rounded bg-white px-2 py-1 text-center border border-amber-200">{c}</code>
              ))}
            </div>
          </div>
        )}

        {!enabled && !setupData && (
          <button
            type="button"
            onClick={() => setupMut.mutate()}
            disabled={setupMut.isPending}
            className="inline-flex items-center gap-2 rounded-lg bg-primary px-4 py-2 text-sm font-semibold text-primary-foreground hover:opacity-95 disabled:opacity-50"
          >
            <KeyRound className="size-4" /> Aktifkan MFA
          </button>
        )}

        {!enabled && setupData && (
          <form onSubmit={onEnable} className="space-y-3 rounded-lg border border-border bg-muted/40 p-4">
            <p className="text-sm font-medium">1. Masukkan secret key ini ke aplikasi autentikator (Google Authenticator / 1Password):</p>
            <div className="rounded-lg border border-border bg-background p-2.5 font-mono text-xs break-all">{setupData.secret}</div>
            <p className="text-xs text-muted-foreground break-all">URI: {setupData.otpauth_uri}</p>
            <div className="max-w-xs space-y-1">
              <label htmlFor="admin-mfa-verify" className="block text-xs font-medium">
                2. Kode 6 digit verifikasi
              </label>
              <input
                id="admin-mfa-verify"
                required
                value={enableCode}
                onChange={(e) => setEnableCode(e.target.value)}
                placeholder="123456"
                className="w-full rounded-lg border border-border bg-background px-3 py-1.5 text-sm"
              />
            </div>
            <div className="flex gap-2">
              <button
                type="submit"
                disabled={enableMut.isPending || enableCode.trim().length < 6}
                className="rounded-lg bg-primary px-4 py-1.5 text-sm font-semibold text-primary-foreground hover:opacity-95 disabled:opacity-50"
              >
                Verifikasi & Aktifkan
              </button>
              <button
                type="button"
                onClick={() => setSetupData(null)}
                className="rounded-lg border border-border bg-background px-3 py-1.5 text-sm font-medium"
              >
                Batal
              </button>
            </div>
          </form>
        )}

        {enabled && (
          <div className="space-y-4">
            <p className="text-xs text-muted-foreground">
              Aktif sejak {formatDateTime(mfaQ.data.enabled_at)} · Sisa recovery code: {mfaQ.data.recovery_codes_remaining}
            </p>
            <form onSubmit={onDisable} className="grid max-w-lg gap-3 rounded-lg border border-border p-4 sm:grid-cols-2">
              <div>
                <label htmlFor="admin-dis-pw" className="mb-1 block text-xs font-medium">Password</label>
                <input
                  id="admin-dis-pw"
                  type="password"
                  required
                  value={disablePw}
                  onChange={(e) => setDisablePw(e.target.value)}
                  className="w-full rounded-lg border border-border bg-background px-3 py-1.5 text-sm"
                />
              </div>
              <div>
                <label htmlFor="admin-dis-code" className="mb-1 block text-xs font-medium">Kode MFA / Recovery</label>
                <input
                  id="admin-dis-code"
                  required
                  value={disableCode}
                  onChange={(e) => setDisableCode(e.target.value)}
                  className="w-full rounded-lg border border-border bg-background px-3 py-1.5 text-sm"
                />
              </div>
              <div className="sm:col-span-2">
                <button
                  type="submit"
                  disabled={disableMut.isPending}
                  className="rounded-lg bg-red-600 px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-red-500 disabled:opacity-50"
                >
                  Nonaktifkan MFA
                </button>
              </div>
            </form>
          </div>
        )}
      </div>
    </div>
  );
}
