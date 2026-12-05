import type { Metadata } from "next";
import { JetBrains_Mono, Plus_Jakarta_Sans } from "next/font/google";
import { SITE_URL } from "@/lib/site";
import "./globals.css";

const jakarta = Plus_Jakarta_Sans({
  subsets: ["latin"],
  weight: ["400", "500", "600", "700"],
  variable: "--font-jakarta",
  display: "swap",
});

const jetbrains = JetBrains_Mono({
  subsets: ["latin"],
  weight: ["400", "500", "600"],
  variable: "--font-jetbrains",
  display: "swap",
});

export const metadata: Metadata = {
  metadataBase: new URL(SITE_URL),
  title: {
    default: "Procura — Platform Procurement & Purchasing Management B2B",
    template: "%s | Procura",
  },
  description:
    "Kendalikan seluruh proses pengadaan perusahaan dari Purchase Request, approval bertingkat, perbandingan quotation, hingga Purchase Order yang terhubung langsung dengan anggaran departemen secara real-time.",
  keywords: [
    "procurement management",
    "purchasing software",
    "purchase request",
    "purchase order",
    "budget control",
    "approval workflow",
    "B2B SaaS Indonesia",
  ],
  openGraph: {
    type: "website",
    locale: "id_ID",
    url: SITE_URL,
    siteName: "Procura",
    title: "Procura — Platform Procurement & Purchasing Management B2B",
    description:
      "Kelola PR, approval bertingkat, quotation vendor, PO, GRN, dan kontrol budget departemen secara atomik dengan audit trail lengkap.",
    images: [{ url: "/og-image.svg", width: 1200, height: 630, alt: "Procura B2B Procurement Management Platform" }],
  },
  twitter: {
    card: "summary_large_image",
    title: "Procura — Procurement Management Platform",
    description: "Alur pengadaan B2B transparan dari PR hingga PO & GRN dengan kontrol budget real-time.",
    images: ["/og-image.svg"],
  },
  icons: {
    icon: "/favicon.svg",
  },
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="id" className={`${jakarta.variable} ${jetbrains.variable}`}>
      <body className="min-h-screen font-sans antialiased">{children}</body>
    </html>
  );
}
