function sanitizeBaseUrl(raw: string | undefined, fallback: string): string {
  const candidate = (raw ?? "").trim();
  if (!candidate) return fallback;
  try {
    const parsed = new URL(candidate);
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") {
      return fallback;
    }
    return parsed.toString().replace(/\/+$/, "");
  } catch {
    return fallback;
  }
}

export const APP_URL = sanitizeBaseUrl(process.env.NEXT_PUBLIC_APP_URL, "http://localhost:5173");
export const SITE_URL = sanitizeBaseUrl(process.env.NEXT_PUBLIC_SITE_URL, "https://procura.com");

export const APP_LINKS = {
  login: `${APP_URL}/login`,
  register: `${APP_URL}/register`,
} as const;
