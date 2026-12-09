import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { KeyRound, Laptop, ShieldCheck } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { PageHeader, errorMessage } from "@/components/common";
import { api } from "@/lib/api";
import { formatDateTime } from "@/lib/format";

interface MFAStatus {
  enabled: boolean;
  enabled_at: string | null;
  recovery_codes_remaining: number;
}

interface MFASetup {
  secret: string;
  otpauth_uri: string;
}

interface ActiveSession {
  id: string;
  organization_id: string | null;
  user_agent: string | null;
  ip: string | null;
  created_at: string;
  expires_at: string;
}

export function SecurityPage() {
  const qc = useQueryClient();
  const [setupData, setSetupData] = useState<MFASetup | null>(null);
  const [enableCode, setEnableCode] = useState("");
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
  const [disablePw, setDisablePw] = useState("");
  const [disableCode, setDisableCode] = useState("");

  const mfaQ = useQuery({
    queryKey: ["auth", "mfa"],
    queryFn: () => api<MFAStatus>("/auth/mfa"),
  });

  const sessionsQ = useQuery({
    queryKey: ["auth", "sessions"],
    queryFn: () => api<{ items: ActiveSession[] }>("/auth/sessions"),
  });

  const setupMut = useMutation({
    mutationFn: () => api<MFASetup>("/auth/mfa/setup", { method: "POST" }),
    onSuccess: (data) => setSetupData(data),
    onError: (err) => toast.error(errorMessage(err)),
  });

  const enableMut = useMutation({
    mutationFn: (code: string) => api<{ enabled: boolean; recovery_codes: string[] }>("/auth/mfa/enable", { method: "POST", body: { code } }),
    onSuccess: (res) => {
      setRecoveryCodes(res.recovery_codes);
      setSetupData(null);
      setEnableCode("");
      void qc.invalidateQueries({ queryKey: ["auth", "mfa"] });
      toast.success("MFA berhasil diaktifkan. Simpan recovery code Anda di tempat aman.");
    },
    onError: (err) => toast.error(errorMessage(err)),
  });

  const disableMut = useMutation({
    mutationFn: (body: { password: string; code: string }) => api("/auth/mfa/disable", { method: "POST", body }),
    onSuccess: () => {
      setDisablePw("");
      setDisableCode("");
      setRecoveryCodes(null);
      void qc.invalidateQueries({ queryKey: ["auth", "mfa"] });
      toast.success("MFA dinonaktifkan.");
    },
    onError: (err) => toast.error(errorMessage(err)),
  });

  const revokeAllMut = useMutation({
    mutationFn: () => api<{ revoked: number }>("/auth/sessions/revoke-all", { method: "POST" }),
    onSuccess: (res) => {
      void qc.invalidateQueries({ queryKey: ["auth", "sessions"] });
      toast.success(`${res.revoked} sesi aktif dicabut.`);
    },
    onError: (err) => toast.error(errorMessage(err)),
  });

  function onEnable(e: FormEvent) {
    e.preventDefault();
    enableMut.mutate(enableCode.trim());
  }

  function onDisable(e: FormEvent) {
    e.preventDefault();
    disableMut.mutate({ password: disablePw, code: disableCode.trim() });
  }

  const enabled = mfaQ.data?.enabled ?? false;
  const sessions = sessionsQ.data?.items ?? [];

  return (
    <div className="space-y-6">
      <PageHeader
        title="Keamanan Akun & Sesi"
        description="Kelola autentikasi dua faktor (TOTP MFA) dan pantau sesi login aktif Anda."
      />

      <Card>
        <CardHeader>
          <div className="flex items-center justify-between gap-2">
            <CardTitle className="flex items-center gap-2 text-base">
              <ShieldCheck className="size-4 text-primary" />
              Autentikasi Dua Faktor (MFA / TOTP)
            </CardTitle>
            <Badge variant={enabled ? "default" : "outline"}>{enabled ? "Aktif" : "Belum Aktif"}</Badge>
          </div>
          <CardDescription>
            Lindungi akun Anda dengan kode 6 digit dari Google Authenticator, Authy, atau 1Password.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          {recoveryCodes && (
            <div className="rounded-lg border border-amber-300 bg-amber-50 p-4 text-xs dark:border-amber-800 dark:bg-amber-950/40">
              <p className="font-semibold">Simpan Recovery Code Anda (hanya ditampilkan sekali):</p>
              <div className="mt-2 grid grid-cols-2 gap-2 font-mono sm:grid-cols-4">
                {recoveryCodes.map((c) => (
                  <code key={c} className="rounded bg-background px-2 py-1 text-center">{c}</code>
                ))}
              </div>
            </div>
          )}

          {!enabled && !setupData && (
            <Button onClick={() => setupMut.mutate()} disabled={setupMut.isPending}>
              <KeyRound className="size-4" /> Aktifkan MFA
            </Button>
          )}

          {!enabled && setupData && (
            <form onSubmit={onEnable} className="space-y-3 rounded-lg border bg-muted/30 p-4">
              <p className="text-sm font-medium">1. Tambahkan secret key ini ke aplikasi autentikator Anda:</p>
              <div className="rounded bg-background p-2.5 font-mono text-xs break-all border">{setupData.secret}</div>
              <p className="text-xs text-muted-foreground break-all">URI: {setupData.otpauth_uri}</p>
              <div className="max-w-xs space-y-1.5">
                <Label htmlFor="mfa-verify">2. Masukkan kode 6 digit untuk konfirmasi</Label>
                <Input
                  id="mfa-verify"
                  inputMode="numeric"
                  placeholder="123456"
                  value={enableCode}
                  onChange={(e) => setEnableCode(e.target.value)}
                  required
                />
              </div>
              <div className="flex gap-2">
                <Button type="submit" disabled={enableMut.isPending || enableCode.trim().length < 6}>
                  Verifikasi & Aktifkan
                </Button>
                <Button type="button" variant="outline" onClick={() => setSetupData(null)}>
                  Batal
                </Button>
              </div>
            </form>
          )}

          {enabled && (
            <div className="space-y-4">
              <p className="text-xs text-muted-foreground">
                Diaktifkan pada {formatDateTime(mfaQ.data?.enabled_at)} · Sisa recovery code: {mfaQ.data?.recovery_codes_remaining ?? 0}
              </p>
              <form onSubmit={onDisable} className="grid max-w-lg gap-3 rounded-lg border p-4 sm:grid-cols-2">
                <div className="space-y-1.5">
                  <Label htmlFor="mfa-dis-pw">Password saat ini</Label>
                  <Input id="mfa-dis-pw" type="password" required value={disablePw} onChange={(e) => setDisablePw(e.target.value)} />
                </div>
                <div className="space-y-1.5">
                  <Label htmlFor="mfa-dis-code">Kode MFA / Recovery</Label>
                  <Input id="mfa-dis-code" required value={disableCode} onChange={(e) => setDisableCode(e.target.value)} />
                </div>
                <div className="sm:col-span-2">
                  <Button type="submit" variant="destructive" size="sm" disabled={disableMut.isPending}>
                    Nonaktifkan MFA
                  </Button>
                </div>
              </form>
            </div>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-3">
          <div>
            <CardTitle className="flex items-center gap-2 text-base">
              <Laptop className="size-4 text-primary" />
              Sesi Login Aktif ({sessions.length})
            </CardTitle>
            <CardDescription>Daftar refresh token yang masih berlaku untuk akun Anda.</CardDescription>
          </div>
          <Button variant="outline" size="sm" onClick={() => revokeAllMut.mutate()} disabled={revokeAllMut.isPending || sessions.length === 0}>
            Cabut Semua Sesi
          </Button>
        </CardHeader>
        <CardContent>
          {sessions.length === 0 ? (
            <p className="text-sm text-muted-foreground">Tidak ada sesi refresh aktif.</p>
          ) : (
            <ul className="divide-y text-sm">
              {sessions.map((s) => (
                <li key={s.id} className="flex flex-wrap items-center justify-between gap-2 py-2.5">
                  <div>
                    <div className="font-medium">{s.user_agent || "Perangkat tidak diketahui"}</div>
                    <div className="font-mono text-xs text-muted-foreground">
                      IP: {s.ip || "-"} · Masuk: {formatDateTime(s.created_at)}
                    </div>
                  </div>
                  <span className="text-xs text-muted-foreground">Berakhir: {formatDateTime(s.expires_at)}</span>
                </li>
              ))}
            </ul>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
