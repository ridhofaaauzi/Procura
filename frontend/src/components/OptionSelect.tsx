import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";

const NONE = "__none__"; // Radix Select tidak menerima nilai string kosong

export interface Option {
  value: string;
  label: string;
}

interface Props {
  id?: string;
  value: string; // "" = tidak ada pilihan
  onChange: (value: string) => void;
  options: readonly Option[];
  placeholder?: string;
  // Bila diisi, tersedia pilihan untuk mengosongkan nilai (mis. "Tanpa manajer").
  noneLabel?: string;
  ariaLabel?: string;
  className?: string;
  disabled?: boolean;
}

// Pembungkus Select shadcn untuk pola yang berulang: nilai string kosong sebagai "tidak ada pilihan".
export function OptionSelect({ id, value, onChange, options, placeholder, noneLabel, ariaLabel, className, disabled }: Props) {
  return (
    <Select value={value === "" && noneLabel ? NONE : value} onValueChange={(v) => onChange(v === NONE ? "" : v)} disabled={disabled}>
      <SelectTrigger id={id} aria-label={ariaLabel} className={className ?? "w-full"}>
        <SelectValue placeholder={placeholder} />
      </SelectTrigger>
      <SelectContent>
        {noneLabel && <SelectItem value={NONE}>{noneLabel}</SelectItem>}
        {options.map((o) => (
          <SelectItem key={o.value} value={o.value}>
            {o.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
