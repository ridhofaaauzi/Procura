import { useState, type FormEvent } from "react";
import { Link, useNavigate } from "react-router-dom";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { errorMessage } from "@/components/common";
import { useAuth } from "@/providers/auth";
import { DEFAULT_LANDING } from "@/lib/redirect";

// Token undangan dibaca dari fragmen URL (#token=...). Fragmen tidak ikut terkirim ke server atau log proxy,
// dan segera dihapus dari address bar/riwayat setelah dibaca.
function readTokenOnce(): string {
  const token = new URLSearchParams(window.location.hash.replace(/^#/, "")).get("token") ?? "";
  if (token) window.history.replaceState(null, "", window.location.pathname + window.location.search);
  return token;
}

export function AcceptInvitationPage() {
  const { acceptInvitation } = useAuth();
  const navigate = useNavigate();
  const [token] = useState(readTokenOnce);
  const [fullName, setFullName] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const valid = fullName.trim() !== "" && password.length >= 10;

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy || !valid) return;
    setBusy(true);
    setError(null);
    try {
      await acceptInvitation({ token, password, full_name: fullName.trim() });
      navigate(DEFAULT_LANDING, { replace: true });
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="flex min-h-screen items-center justify-center bg-muted/30 p-4">
      <Card className="w-full max-w-md">
        <CardHeader>
          <CardTitle className="text-2xl">Terima undangan</CardTitle>
          <CardDescription>Buat akun untuk bergabung ke organisasi.</CardDescription>
        </CardHeader>
        <CardContent>
          {token === "" ? (
            <div role="alert" className="space-y-3 text-sm">
              <p>Tautan undangan tidak valid atau tokennya hilang. Buka kembali tautan dari email undangan Anda.</p>
              <Link to="/login" className="underline">
                Ke halaman masuk
              </Link>
            </div>
          ) : (
            <form onSubmit={submit} className="space-y-4" noValidate>
              <div className="space-y-2">
                <Label htmlFor="full_name">Nama lengkap</Label>
                <Input id="full_name" autoComplete="name" value={fullName} onChange={(e) => setFullName(e.target.value)} required />
              </div>
              <div className="space-y-2">
                <Label htmlFor="password">Password</Label>
                <Input id="password" type="password" autoComplete="new-password" aria-describedby="pw-hint" value={password} onChange={(e) => setPassword(e.target.value)} required />
                <p id="pw-hint" className="text-sm text-muted-foreground">
                  Minimal 10 karakter.
                </p>
              </div>
              {error && (
                <p role="alert" className="text-sm text-destructive">
                  {error}
                </p>
              )}
              <Button type="submit" className="w-full" disabled={busy || !valid}>
                {busy ? "Memproses..." : "Terima undangan"}
              </Button>
            </form>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
