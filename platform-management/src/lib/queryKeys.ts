export const adminKeys = {
  overview: () => ["admin", "overview"] as const,
  organizationsAll: () => ["admin", "organizations"] as const,
  organizations: (f: { q: string; plan: string; status: string }) => ["admin", "organizations", f] as const,
  invoicesAll: () => ["admin", "invoices"] as const,
  invoices: (status: string) => ["admin", "invoices", status] as const,
  webhooks: () => ["admin", "webhooks"] as const,
  auditLogs: () => ["admin", "audit-logs"] as const,
};
