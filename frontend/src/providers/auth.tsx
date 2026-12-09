import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { api, hasStoredRefresh, refreshSession, setSession, setSessionLostHandler } from "@/lib/api";
import type { Me, Membership, Session } from "@/lib/types";

type Status = "loading" | "anonymous" | "authenticated";

interface AuthValue {
  status: Status;
  me: Me | null;
  permissions: ReadonlySet<string>;
  activeMembership: Membership | null;
  activeRole: string | null;
  can: (permission: string) => boolean;
  login: (email: string, password: string, mfaCode?: string) => Promise<void>;
  register: (input: { email: string; password: string; full_name: string; organization_name: string }) => Promise<void>;
  acceptInvitation: (input: { token: string; password: string; full_name: string }) => Promise<void>;
  switchOrganization: (organizationId: string) => Promise<void>;
  logout: () => Promise<void>;
}

const AuthContext = createContext<AuthValue | null>(null);

const PERMISSION_REFRESH_MS = 60_000;

export function sameSet(a: ReadonlySet<string>, b: readonly string[]): boolean {
  return a.size === b.length && b.every((p) => a.has(p));
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const qc = useQueryClient();
  const [status, setStatus] = useState<Status>("loading");
  const [me, setMe] = useState<Me | null>(null);
  const [permissions, setPermissions] = useState<ReadonlySet<string>>(new Set());

  const loadProfile = useCallback(async () => {
    const [profile, perms] = await Promise.all([
      api<Me>("/me"),
      api<{ permissions: string[] }>("/me/permissions"),
    ]);
    setMe(profile);
    setPermissions(new Set(perms.permissions));
    setStatus("authenticated");
  }, []);

  const clear = useCallback(() => {
    setSession(null);
    setMe(null);
    setPermissions(new Set());
    setStatus("anonymous");
    qc.clear();
  }, [qc]);

  // Pulihkan sesi saat halaman dimuat: access token hilang, refresh token ada di sessionStorage.
  useEffect(() => {
    setSessionLostHandler(clear);
    let cancelled = false;
    (async () => {
      if (!hasStoredRefresh() || !(await refreshSession())) {
        if (!cancelled) setStatus("anonymous");
        return;
      }
      try {
        await loadProfile();
      } catch {
        if (!cancelled) clear();
      }
    })();
    return () => {
      cancelled = true;
      setSessionLostHandler(null);
    };
  }, [clear, loadProfile]);

  // Perubahan role/permission oleh admin tidak boleh membuat menu usang sampai logout: muat ulang saat tab
  // kembali aktif (maksimal sekali per menit). Backend tetap menegakkan hak akses sebenarnya.
  useEffect(() => {
    if (status !== "authenticated") return;
    let last = Date.now();
    const refresh = async () => {
      if (document.visibilityState !== "visible" || Date.now() - last < PERMISSION_REFRESH_MS) return;
      last = Date.now();
      try {
        const { permissions: next } = await api<{ permissions: string[] }>("/me/permissions");
        setPermissions((prev) => (sameSet(prev, next) ? prev : new Set(next)));
      } catch {
        // gagal sementara: pakai permission terakhir
      }
    };
    document.addEventListener("visibilitychange", refresh);
    window.addEventListener("focus", refresh);
    return () => {
      document.removeEventListener("visibilitychange", refresh);
      window.removeEventListener("focus", refresh);
    };
  }, [status]);

  const startSession = useCallback(
    async (s: Session) => {
      setSession(s);
      qc.clear();
      await loadProfile();
    },
    [loadProfile, qc],
  );

  const value = useMemo<AuthValue>(() => {
    const active = me?.memberships.find((m) => m.organization_id === me.active_organization_id) ?? null;
    return {
      status,
      me,
      permissions,
      activeMembership: active,
      activeRole: active?.role ?? null,
      can: (p) => permissions.has(p),
      login: async (email, password, mfaCode) => {
        const body = mfaCode ? { email, password, mfa_code: mfaCode } : { email, password };
        await startSession(await api<Session>("/auth/login", { body, auth: false }));
      },
      register: async (input) => {
        await startSession(await api<Session>("/auth/register", { body: input, auth: false }));
      },
      acceptInvitation: async (input) => {
        await startSession(await api<Session>("/invitations/accept", { body: input, auth: false }));
      },
      switchOrganization: async (organizationId) => {
        const rt = sessionStorage.getItem("procura.refresh");
        if (!rt) throw new Error("Sesi tidak ditemukan; silakan masuk kembali.");
        const next = await api<Session>("/auth/switch-org", {
          body: { refresh_token: rt, organization_id: organizationId },
          auth: false,
        });
        await startSession(next);
      },
      logout: async () => {
        const rt = sessionStorage.getItem("procura.refresh");
        try {
          if (rt) await api("/auth/logout", { body: { refresh_token: rt }, auth: false });
        } catch {
          // tetap keluar di sisi klien
        }
        clear();
      },
    };
  }, [status, me, permissions, startSession, clear]);

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthValue {
  const v = useContext(AuthContext);
  if (!v) throw new Error("useAuth harus dipakai di dalam AuthProvider");
  return v;
}
