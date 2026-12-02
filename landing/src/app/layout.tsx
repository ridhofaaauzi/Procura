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
      "Kelola PR, approval bertingkat, quotation vendor, PO, dan kontrol budget departemen secara atomik dengan audit trail lengkap.",
  },
  twitter: {
    card: "summary_large_image",
    title: "Procura — Procurement Management Platform",
    description: "Alur pengadaan B2B transparan dari PR hingga PO dengan kontrol budget real-time.",
  },
  icons: {
    icon: "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 32'%3E%3Crect width='32' height='32' rx='8' fill='%231e3a6e'/%3E%3Cpath d='M9 22V10h7.5a4.5 4.5 0 0 1 0 9H12.5v3H9zm3.5-6h3.8a1.6 1.6 0 0 0 0-3.2h-3.8V16z' fill='%23fff'/%3E%3Ccircle cx='22.5' cy='21.5' r='2.5' fill='%2338bdf8'/%3E%3C/svg%3E",
  },
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="id" className={`${jakarta.variable} ${jetbrains.variable}`}>
      <body className="min-h-screen font-sans antialiased">{children}</body>
    </html>
  );
}
