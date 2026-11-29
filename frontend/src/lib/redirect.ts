export const DEFAULT_LANDING = "/purchase-requests";

// Tujuan setelah login hanya boleh berupa path internal. Awalan "//" atau "/\" ditafsirkan browser sebagai
// URL lain (protocol-relative), jadi ditolak untuk mencegah open redirect.
export function safeRedirect(target: unknown, fallback: string = DEFAULT_LANDING): string {
  if (typeof target !== "string" || target === "") return fallback;
  if (!target.startsWith("/") || target.startsWith("//") || target.includes("\\")) return fallback;
  // karakter kontrol (mis. tab/newline) dibuang browser sehingga "/\t/evil.com" menjadi "//evil.com"
  if ([...target].some((c) => c.charCodeAt(0) < 0x20 || c.charCodeAt(0) === 0x7f)) return fallback;
  if (target.startsWith("/login") || target.startsWith("/register")) return fallback; // hindari loop
  return target;
}
