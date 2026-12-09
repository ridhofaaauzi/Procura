import { useState, type FormEvent } from "react";
import { Link, Navigate, useLocation, useNavigate } from "react-router-dom";
import { CheckCircle2, ShieldCheck, Wallet } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { BrandLogo } from "@/components/BrandLogo";
import { errorMessage } from "@/components/common";
import { ApiError } from "@/lib/api";
import { useAuth } from "@/providers/auth";
import { DEFAULT_LANDING, safeRedirect } from "@/lib/redirect";

const HIGHLIGHTS = [
  {
    icon: CheckCircle2,
    title: "Workflow approval bertingkat",
    desc: "Pengajuan PR hingga persetujuan lintas departemen dengan jejak revisi yang terkunci.",
  },
  {
    icon: Wallet,
    title: "Kontrol budget real-time",
    desc: "Reservasi dan konsumsi anggaran atomik untuk mencegah pembelian melebihi pagu.",
  },
  {
    icon: ShieldCheck,
    title: "Audit trail & RBAC ketat",
    desc: "Isolasi multi-tenant, hak akses granular, dan catatan audit tidak dapat diubah.",
  },
];

function Shell({ title, description, children }: { title: string; description: string; children: React.ReactNode }) {
  return (
    <div className="grid min-h-screen lg:grid-cols-2">
      <div className="relative hidden flex-col justify-between overflow-hidden bg-gradient-to-br from-primary via-primary to-slate-900 p-10 text-primary-foreground lg:flex">
        <div
          className="pointer-events-none absolute inset-0 opacity-15"
          style={{
            backgroundImage: "radial-gradient(circle at 1px 1px, rgba(255,255,255,0.6) 1px, transparent 0)",
            backgroundSize: "24px 24px",
          }}
        />
        <div className="relative z-10">
          <BrandLogo inverted />
        </div>
        <div className="relative z-10 max-w-md space-y-6">
          <div className="space-y-2">
            <h2 className="text-3xl font-bold tracking-tight text-white">
              Kendalikan pengadaan perusahaan dalam satu alur transparan.
            </h2>
            <p className="text-sm leading-relaxed text-white/75">
              Dari Purchase Request, approval, perbandingan quotation, hingga Purchase Order — terhubung langsung dengan anggaran organisasi.
            </p>
          </div>
          <ul className="space-y-4 pt-2">
            {HIGHLIGHTS.map(({ icon: Icon, title: itemTitle, desc }) => (
              <li key={itemTitle} className="flex items-start gap-3">
                <span className="mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-lg bg-white/10 text-sky-300">
                  <Icon className="size-4" />
                </span>
                <div>
                  <p className="text-sm font-semibold text-white">{itemTitle}</p>
                  <p className="text-xs leading-relaxed text-white/70">{desc}</p>
                </div>
              </li>
            ))}
          </ul>
        </div>
        <p className="relative z-10 text-xs text-white/50">Procura · B2B Procurement Management Platform</p>
      </div>

      <div className="flex flex-col items-center justify-center bg-slate-50/70 p-6 sm:p-10 dark:bg-background">
        <div className="mb-6 lg:hidden">
          <BrandLogo />
        </div>
        <Card className="w-full max-w-md shadow-sm">
          <CardHeader>
            <CardTitle className="text-2xl font-bold tracking-tight">{title}</CardTitle>
            <CardDescription>{description}</CardDescription>
          </CardHeader>
          <CardContent>{children}</CardContent>
        </Card>
      </div>
    </div>
  );
}

function useRedirectTarget(): string {
  const loc = useLocation();
  return safeRedirect((loc.state as { from?: unknown } | null)?.from);
}

export function LoginPage() {
  const { status, login } = useAuth();
  const navigate = useNavigate();
  const target = useRedirectTarget();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [mfaCode, setMfaCode] = useState("");
  const [needMFA, setNeedMFA] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  if (status === "authenticated") return <Navigate to={target} replace />;

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await login(email, password, needMFA ? mfaCode.trim() : undefined);
      navigate(target, { replace: true });
    } catch (err) {
      if (err instanceof ApiError && err.code === "mfa_required") {
        setNeedMFA(true);
        setError("Masukkan kode 6 digit dari aplikasi autentikator atau recovery code Anda.");
      } else {
        setError(errorMessage(err));
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <Shell title="Masuk ke Procura" description="Gunakan akun organisasi Anda.">
      <form onSubmit={submit} className="space-y-4" noValidate>
        <div className="space-y-2">
          <Label htmlFor="email">Email</Label>
          <Input id="email" type="email" autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} required />
        </div>
        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <Label htmlFor="password">Password</Label>
            <Link to="/forgot-password" className="text-xs text-muted-foreground underline hover:text-foreground">
              Lupa password?
            </Link>
          </div>
          <Input id="password" type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} required />
        </div>
        {needMFA && (
          <div className="space-y-2">
            <Label htmlFor="mfa-code">Kode MFA / Recovery Code</Label>
            <Input
              id="mfa-code"
              inputMode="text"
              autoComplete="one-time-code"
              placeholder="123456 atau XXXX-XXXX"
              value={mfaCode}
              onChange={(e) => setMfaCode(e.target.value)}
              required
            />
          </div>
        )}
        {error && (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        )}
        <Button type="submit" className="w-full" disabled={busy || !email || !password || (needMFA && !mfaCode.trim())}>
          {busy ? "Memproses..." : needMFA ? "Verifikasi & Masuk" : "Masuk"}
        </Button>
        <p className="text-center text-sm text-muted-foreground">
          Belum punya organisasi?{" "}
          <Link to="/register" className="underline">
            Daftar
          </Link>
        </p>
      </form>
    </Shell>
  );
}

export function RegisterPage() {
  const { status, register } = useAuth();
  const navigate = useNavigate();
  const [f, setF] = useState({ full_name: "", organization_name: "", email: "", password: "" });
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  if (status === "authenticated") return <Navigate to={DEFAULT_LANDING} replace />;

  const set = (k: keyof typeof f) => (e: React.ChangeEvent<HTMLInputElement>) => setF({ ...f, [k]: e.target.value });
  const tooShort = f.password.length > 0 && f.password.length < 10;

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await register(f);
      navigate(DEFAULT_LANDING, { replace: true });
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Shell title="Buat organisasi" description="Anda menjadi owner organisasi baru.">
      <form onSubmit={submit} className="space-y-4" noValidate>
        <div className="space-y-2">
          <Label htmlFor="full_name">Nama lengkap</Label>
          <Input id="full_name" value={f.full_name} onChange={set("full_name")} autoComplete="name" required />
        </div>
        <div className="space-y-2">
          <Label htmlFor="org">Nama organisasi</Label>
          <Input id="org" value={f.organization_name} onChange={set("organization_name")} required />
        </div>
        <div className="space-y-2">
          <Label htmlFor="email">Email</Label>
          <Input id="email" type="email" value={f.email} onChange={set("email")} autoComplete="username" required />
        </div>
        <div className="space-y-2">
          <Label htmlFor="password">Password</Label>
          <Input id="password" type="password" value={f.password} onChange={set("password")} autoComplete="new-password" aria-describedby="pw-hint" required />
          <p id="pw-hint" className={tooShort ? "text-sm text-destructive" : "text-sm text-muted-foreground"}>
            Minimal 10 karakter.
          </p>
        </div>
        {error && (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        )}
        <Button type="submit" className="w-full" disabled={busy || !f.full_name || !f.organization_name || !f.email || f.password.length < 10}>
          {busy ? "Memproses..." : "Daftar"}
        </Button>
        <p className="text-center text-sm text-muted-foreground">
          Sudah punya akun?{" "}
          <Link to="/login" className="underline">
            Masuk
          </Link>
        </p>
      </form>
    </Shell>
  );
}
