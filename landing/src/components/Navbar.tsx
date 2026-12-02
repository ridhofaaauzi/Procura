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
    <header className="sticky top-0 z-30 border-b border-border/80 bg-background/90 backdrop-blur-md">
      <div className="mx-auto flex h-16 max-w-6xl items-center justify-between gap-4 px-4 sm:px-6">
        <Link href="/" className="focus-visible:outline-none">
          <BrandLogo />
        </Link>

        <nav className="hidden items-center gap-6 md:flex" aria-label="Navigasi situs">
          {NAV_LINKS.map((item) => (
            <a
              key={item.href}
              href={item.href}
              className="text-sm font-medium text-muted-foreground transition-colors hover:text-foreground"
            >
              {item.label}
            </a>
          ))}
        </nav>

        <div className="flex items-center gap-2.5">
          <a
            href={APP_LINKS.login}
            className="rounded-lg px-3.5 py-2 text-sm font-medium text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
          >
            Masuk
          </a>
          <a
            href={APP_LINKS.register}
            className="inline-flex items-center gap-1.5 rounded-lg bg-primary px-4 py-2 text-sm font-semibold text-primary-foreground shadow-xs transition-opacity hover:opacity-95"
          >
            Coba Gratis
            <ArrowRight className="size-3.5" aria-hidden="true" />
          </a>
        </div>
      </div>
    </header>
  );
}
