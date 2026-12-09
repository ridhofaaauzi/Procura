interface Props {
  size?: "sm" | "md";
  subtitle?: string;
}

export function BrandLogo({ size = "md", subtitle }: Props) {
  const iconSize = size === "sm" ? "size-7" : "size-8";
  const textSize = size === "sm" ? "text-sm" : "text-base";

  return (
    <span className="inline-flex select-none items-center gap-2.5">
      <svg viewBox="0 0 32 32" className={`${iconSize} shrink-0`} aria-hidden="true" fill="none" xmlns="http://www.w3.org/2000/svg">
        <rect width="32" height="32" rx="8" className="fill-primary" />
        <path d="M9.5 22.5V9.5h7.2a4.6 4.6 0 0 1 0 9.2H13v3.8H9.5zm3.5-6.8h3.5a1.65 1.65 0 0 0 0-3.3H13v3.3z" fill="#ffffff" />
        <circle cx="22.5" cy="21.5" r="2.5" fill="#38bdf8" />
      </svg>
      <span className="flex flex-col leading-tight">
        <span className={`${textSize} font-bold tracking-tight text-foreground`}>Procura</span>
        {subtitle && <span className="text-[11px] font-medium text-muted-foreground">{subtitle}</span>}
      </span>
    </span>
  );
}
