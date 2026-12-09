import { useState, type FormEvent } from "react";
import { Navigate, useNavigate } from "react-router-dom";
import { ShieldCheck } from "lucide-react";
import { toast } from "sonner";
import { BrandLogo } from "@/components/BrandLogo";
import { ApiError } from "@/lib/api";
import { errorMessage } from "@/lib/format";
import { useAdminAuth } from "@/providers/auth";

export function LoginPage() {
  const { status, login } = useAdminAuth();
  const navigate = useNavigate();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [mfaCode, setMfaCode] = useState("");
  const [needMFA, setNeedMFA] = useState(false);
  const [submitting, setSubmitting] = useState(false);

  if (status === "authenticated") return <Navigate to="/" replace />;

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    if (!email.trim() || !password) return;
    setSubmitting(true);
    try {
      if (needMFA) {
        await login(email.trim(), password, mfaCode.trim());
      } else {
        await login(email.trim(), password);
      }
      navigate("/", { replace: true });
    } catch (err) {
      if (err instanceof ApiError && err.code === "mfa_required") {
        setNeedMFA(true);
        toast.info("Masukkan kode MFA 6 digit atau recovery code Anda.");
      } else {
        toast.error(errorMessage(err));
      }
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="relative flex min-h-screen items-center justify-center overflow-hidden bg-gradient-to-b from-slate-50 via-white to-slate-50 px-4 text-foreground">
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -top-24 left-1/2 h-80 w-[620px] -translate-x-1/2 rounded-full bg-gradient-to-r from-primary/12 via-sky-300/18 to-primary/10 blur-3xl"
      />
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-0 opacity-35"
        style={{
          backgroundImage: "radial-gradient(circle at 1px 1px, oklch(0.84 0.02 258) 1px, transparent 0)",
          backgroundSize: "28px 28px",
        }}
      />

      <div className="relative w-full max-w-md rounded-2xl border border-border bg-card p-8 shadow-xl shadow-slate-900/5">
        <div className="mb-6 space-y-3">
          <div className="flex items-center justify-between">
            <BrandLogo />
            <span className="inline-flex items-center gap-1 rounded-full bg-primary/10 px-2.5 py-1 text-[11px] font-semibold text-primary">
              <ShieldCheck className="size-3.5" aria-hidden="true" />
              Superadmin
            </span>
          </div>
          <div>
            <h1 className="text-lg font-bold tracking-tight text-foreground">Procura Platform Management</h1>
            <p className="mt-0.5 text-xs text-muted-foreground">Masuk khusus operator internal & superadmin</p>
          </div>
        </div>

        <form onSubmit={(e) => void onSubmit(e)} className="space-y-4">
          <div>
            <label htmlFor="admin-email" className="mb-1.5 block text-xs font-medium text-foreground">
              Email Operator
            </label>
            <input
              id="admin-email"
              type="email"
              required
              autoComplete="username"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="admin@procura.id"
              className="w-full rounded-lg border border-border bg-background px-3 py-2 text-sm text-foreground placeholder:text-muted-foreground/70 focus:border-primary focus:outline-none focus:ring-2 focus:ring-primary/20"
            />
          </div>

          <div>
            <label htmlFor="admin-password" className="mb-1.5 block text-xs font-medium text-foreground">
              Password
            </label>
            <input
              id="admin-password"
              type="password"
              required
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className="w-full rounded-lg border border-border bg-background px-3 py-2 text-sm text-foreground placeholder:text-muted-foreground/70 focus:border-primary focus:outline-none focus:ring-2 focus:ring-primary/20"
            />
          </div>

          {needMFA && (
            <div>
              <label htmlFor="admin-mfa" className="mb-1.5 block text-xs font-medium text-foreground">
                Kode MFA / Recovery Code
              </label>
              <input
                id="admin-mfa"
                type="text"
                required
                autoComplete="one-time-code"
                placeholder="123456 atau XXXX-XXXX"
                value={mfaCode}
                onChange={(e) => setMfaCode(e.target.value)}
                className="w-full rounded-lg border border-border bg-background px-3 py-2 text-sm text-foreground placeholder:text-muted-foreground/70 focus:border-primary focus:outline-none focus:ring-2 focus:ring-primary/20"
              />
            </div>
          )}

          <button
            type="submit"
            disabled={submitting}
            className="w-full rounded-xl bg-primary px-4 py-2.5 text-sm font-semibold text-primary-foreground shadow-sm shadow-primary/20 transition-all hover:opacity-95 disabled:opacity-50"
          >
            {submitting ? "Memproses..." : needMFA ? "Verifikasi & Masuk" : "Masuk"}
          </button>
        </form>

        <p className="mt-6 border-t border-border pt-4 text-center text-[11px] text-muted-foreground">
          Sesi operator terisolasi dari akun tenant & seluruh aksi tercatat di audit trail.
        </p>
      </div>
    </div>
  );
}
