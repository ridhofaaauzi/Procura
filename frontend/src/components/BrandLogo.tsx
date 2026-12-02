import { cn } from "@/lib/utils";

interface Props {
  inverted?: boolean;
  size?: "sm" | "md";
  className?: string;
}

export function BrandLogo({ inverted = false, size = "md", className }: Props) {
  const iconSize = size === "sm" ? "size-7" : "size-8";
  const textSize = size === "sm" ? "text-base" : "text-lg";

  return (
    <span className={cn("inline-flex items-center gap-2.5 select-none", className)}>
      <svg
        viewBox="0 0 32 32"
        className={cn(iconSize, "shrink-0")}
        aria-hidden="true"
        fill="none"
        xmlns="http://www.w3.org/2000/svg"
      >
        <rect
          width="32"
          height="32"
          rx="8"
          className={inverted ? "fill-white/15" : "fill-primary"}
        />
        <path
          d="M9.5 22.5V9.5h7.2a4.6 4.6 0 0 1 0 9.2H13v3.8H9.5zm3.5-6.8h3.5a1.65 1.65 0 0 0 0-3.3H13v3.3z"
          fill="#ffffff"
        />
        <circle cx="22.5" cy="21.5" r="2.5" fill="#38bdf8" />
      </svg>
      <span className={cn(textSize, "font-bold tracking-tight", inverted ? "text-white" : "text-foreground")}>
        Procura
      </span>
    </span>
  );
}
