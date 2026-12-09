import Link from "next/link";
import { ArrowRight } from "lucide-react";
import { APP_LINKS } from "@/lib/site";
import { BrandLogo } from "./BrandLogo";

const NAV_LINKS = [
  { href: "#alur-kerja", label: "Alur Kerja" },
  { href: "#fitur", label: "Fitur" },
  { href: "#peran", label: "Untuk Tim" },
  { href: "#keamanan", label: "Keamanan" },
  { href: "#harga", label: "Harga" },
  { href: "#faq", label: "FAQ" },
] as const;

export function Navbar() {
  return (
    <header className="sticky top-0 z-30 border-b border-slate-200/70 bg-white/80 backdrop-blur-xl">
      <div className="mx-auto flex h-16 max-w-6xl items-center justify-between gap-4 px-4 sm:px-6">
        <Link href="/" className="transition-opacity hover:opacity-90 focus-visible:outline-none">
          <BrandLogo />
        </Link>

        <nav className="hidden items-center gap-1 rounded-full border border-slate-200/70 bg-slate-50/80 p-1 md:flex" aria-label="Navigasi situs">
          {NAV_LINKS.map((item) => (
            <a
              key={item.href}
              href={item.href}
              className="rounded-full px-3.5 py-1.5 text-xs font-medium text-muted-foreground transition-colors hover:bg-white hover:text-foreground hover:shadow-2xs"
            >
              {item.label}
            </a>
          ))}
        </nav>

        <div className="flex items-center gap-2">
          <a
            href={APP_LINKS.login}
            className="rounded-xl px-3.5 py-2 text-sm font-medium text-muted-foreground transition-colors hover:bg-slate-100 hover:text-foreground"
          >
            Masuk
          </a>
          <a
            href={APP_LINKS.register}
            className="group inline-flex items-center gap-1.5 rounded-xl bg-primary px-4 py-2 text-sm font-semibold text-primary-foreground shadow-sm shadow-primary/25 transition-all hover:-translate-y-0.5 hover:shadow-md hover:shadow-primary/30"
          >
            Coba Gratis
            <ArrowRight className="size-3.5 transition-transform group-hover:translate-x-0.5" aria-hidden="true" />
          </a>
        </div>
      </div>
    </header>
  );
}
