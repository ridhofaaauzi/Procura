import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { adminApi, getAdminToken, setAdminToken, setUnauthorizedHandler } from "@/lib/api";
import type { AdminProfile, AdminSession } from "@/lib/types";

interface AuthContextValue {
  status: "loading" | "authenticated" | "anonymous";
  admin: AdminProfile | null;
  login: (email: string, password: string, mfaCode?: string) => Promise<void>;
  logout: () => void;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AdminAuthProvider({ children }: { children: ReactNode }) {
  const qc = useQueryClient();
  const [status, setStatus] = useState<"loading" | "authenticated" | "anonymous">(() =>
    getAdminToken() ? "loading" : "anonymous",
  );
  const [admin, setAdmin] = useState<AdminProfile | null>(null);

  const logout = useCallback(() => {
    setAdminToken(null);
    setAdmin(null);
    setStatus("anonymous");
    qc.clear();
  }, [qc]);

  useEffect(() => {
    setUnauthorizedHandler(logout);
    return () => setUnauthorizedHandler(null);
  }, [logout]);

  useEffect(() => {
    if (!getAdminToken()) return;
    let active = true;
    adminApi<AdminProfile>("/me")
      .then((prof) => {
        if (!active) return;
        setAdmin(prof);
        setStatus("authenticated");
      })
      .catch(() => {
        if (!active) return;
        setAdminToken(null);
        setAdmin(null);
        setStatus("anonymous");
      });
    return () => {
      active = false;
    };
  }, []);

  const login = useCallback(async (email: string, password: string, mfaCode?: string) => {
    const body = mfaCode ? { email, password, mfa_code: mfaCode } : { email, password };
    const sess = await adminApi<AdminSession>("/auth/login", {
      method: "POST",
      body,
      auth: false,
    });
    setAdminToken(sess.access_token);
    setAdmin(sess.admin);
    setStatus("authenticated");
  }, []);

  return <AuthContext.Provider value={{ status, admin, login, logout }}>{children}</AuthContext.Provider>;
}

export function useAdminAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAdminAuth must be used inside AdminAuthProvider");
  return ctx;
}
