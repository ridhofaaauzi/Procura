import { useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { BrandLogo } from "@/components/BrandLogo";
import { errorMessage } from "@/components/common";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { api } from "@/lib/api";

function extractHashToken(): string {
  if (typeof window === "undefined") return "";
  const m = window.location.hash.match(/token=([^&]+)/);
  return m ? decodeURIComponent(m[1]) : "";
}

export function ForgotPasswordPage() {
  const [email, setEmail] = useState("");
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);
  const [devToken, setDevToken] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const res = await api<{ status: string; token?: string }>("/auth/forgot-password", {
        method: "POST",
        body: { email },
        auth: false,
      });
      setDone(true);
      if (res.token) setDevToken(res.token);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="flex min-h-screen flex-col items-center justify-center bg-slate-50/70 p-6 dark:bg-background">
      <div className="mb-6">
        <BrandLogo />
      </div>
      <Card className="w-full max-w-md shadow-sm">
        <CardHeader>
          <CardTitle>Lupa Password</CardTitle>
          <CardDescription>Masukkan email akun Anda untuk menerima tautan reset password (berlaku 30 menit).</CardDescription>
        </CardHeader>
        <CardContent>
          {done ? (
            <div className="space-y-4 text-sm">
              <p className="text-muted-foreground">
                Jika email terdaftar dan aktif, instruksi reset password telah dikirimkan.
              </p>
              {devToken && (
                <div className="rounded-md border bg-muted/50 p-3 text-xs">
                  <p className="font-medium">Mode Pengembangan (SMTP nonaktif):</p>
                  <Link to={`/reset-password#token=${encodeURIComponent(devToken)}`} className="mt-1 inline-block text-primary underline">
                    Lanjut ke halaman Reset Password
                  </Link>
                </div>
              )}
              <Button asChild variant="outline" className="w-full">
                <Link to="/login">Kembali ke Masuk</Link>
              </Button>
            </div>
          ) : (
            <form onSubmit={(e) => void onSubmit(e)} className="space-y-4">
              <div className="space-y-2">
                <Label htmlFor="fp-email">Email</Label>
                <Input id="fp-email" type="email" required value={email} onChange={(e) => setEmail(e.target.value)} />
              </div>
              {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
              <Button type="submit" className="w-full" disabled={busy || !email}>
                {busy ? "Mengirim..." : "Kirim Tautan Reset"}
              </Button>
              <p className="text-center text-sm text-muted-foreground">
                <Link to="/login" className="underline">Kembali ke Masuk</Link>
              </p>
            </form>
          )}
        </CardContent>
      </Card>
    </div>
  );
}

export function ResetPasswordPage() {
  const [token, setToken] = useState(extractHashToken);
  const [newPassword, setNewPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await api("/auth/reset-password", {
        method: "POST",
        body: { token: token.trim(), new_password: newPassword },
        auth: false,
      });
      setDone(true);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="flex min-h-screen flex-col items-center justify-center bg-slate-50/70 p-6 dark:bg-background">
      <div className="mb-6">
        <BrandLogo />
      </div>
      <Card className="w-full max-w-md shadow-sm">
        <CardHeader>
          <CardTitle>Atur Ulang Password</CardTitle>
          <CardDescription>Setelah password diubah, seluruh sesi login lama akan otomatis dicabut.</CardDescription>
        </CardHeader>
        <CardContent>
          {done ? (
            <div className="space-y-4 text-sm">
              <p className="text-muted-foreground">Password berhasil diperbarui. Silakan masuk dengan password baru Anda.</p>
              <Button asChild className="w-full">
                <Link to="/login">Masuk Sekarang</Link>
              </Button>
            </div>
          ) : (
            <form onSubmit={(e) => void onSubmit(e)} className="space-y-4">
              <div className="space-y-2">
                <Label htmlFor="rp-token">Token Reset</Label>
                <Input id="rp-token" required value={token} onChange={(e) => setToken(e.target.value)} />
              </div>
              <div className="space-y-2">
                <Label htmlFor="rp-pw">Password Baru (min. 10 karakter)</Label>
                <Input id="rp-pw" type="password" required minLength={10} value={newPassword} onChange={(e) => setNewPassword(e.target.value)} />
              </div>
              {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
              <Button type="submit" className="w-full" disabled={busy || !token.trim() || newPassword.length < 10}>
                {busy ? "Menyimpan..." : "Simpan Password Baru"}
              </Button>
            </form>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
