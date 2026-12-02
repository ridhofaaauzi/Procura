const rawAppUrl = process.env.NEXT_PUBLIC_APP_URL ?? "http://localhost:5173";
const rawSiteUrl = process.env.NEXT_PUBLIC_SITE_URL ?? "https://procura.com";

export const APP_URL = rawAppUrl.replace(/\/+$/, "");
export const SITE_URL = rawSiteUrl.replace(/\/+$/, "");

export const APP_LINKS = {
  login: `${APP_URL}/login`,
  register: `${APP_URL}/register`,
} as const;
