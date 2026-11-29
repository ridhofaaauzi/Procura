import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { api, hasStoredRefresh, refreshSession, setSession, setSessionLostHandler } from "./api";
import type { Me, Session } from "./types";

type Status = "loading" | "anonymous" | "authenticated";

interface AuthValue {
  status: Status;
  me: Me | null;
  permissions: ReadonlySet<string>;
  activeRole: string | null;
  can: (permission: string) => boolean;
  login: (email: string, password: string) => Promise<void>;
  register: (input: { email: string; password: string; full_name: string; organization_name: string }) => Promise<void>;
  logout: () => Promise<void>;
}

const AuthContext = createContext<AuthValue | null>(null);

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

  const startSession = useCallback(
    async (s: Session) => {
      setSession(s);
      qc.clear();
      await loadProfile();
    },
    [loadProfile, qc],
  );

  const value = useMemo<AuthValue>(() => {
    const active = me?.memberships.find((m) => m.organization_id === me.active_organization_id);
    return {
      status,
      me,
      permissions,
      activeRole: active?.role ?? null,
      can: (p) => permissions.has(p),
      login: async (email, password) => {
        await startSession(await api<Session>("/auth/login", { body: { email, password }, auth: false }));
      },
      register: async (input) => {
        await startSession(await api<Session>("/auth/register", { body: input, auth: false }));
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
