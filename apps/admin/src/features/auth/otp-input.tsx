import { Input } from "@/components/ui/input";
import { cn } from "@/lib/utils";

/** A six-digit code field: numeric keyboard, one-time-code autofill. */
export function OtpInput({
  id,
  value,
  onChange,
  className,
  ...props
}: {
  id: string;
  value: string;
  onChange: (value: string) => void;
  className?: string;
  "aria-describedby"?: string;
  autoFocus?: boolean;
}) {
  return (
    <Input
      id={id}
      value={value}
      onChange={(e) => onChange(e.target.value.replace(/\D/g, "").slice(0, 6))}
      inputMode="numeric"
      autoComplete="one-time-code"
      pattern="[0-9]{6}"
      maxLength={6}
      required
      className={cn("h-12 text-center font-mono text-2xl tracking-[0.5em]", className)}
      {...props}
    />
  );
}
