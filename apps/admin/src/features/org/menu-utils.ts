export function money(cents: number, currency: string) {
  try {
    return new Intl.NumberFormat(undefined, { style: "currency", currency }).format(cents / 100);
  } catch {
    return `${(cents / 100).toFixed(2)} ${currency}`;
  }
}

export function toCents(text: string) {
  const n = Number(text);
  if (!Number.isFinite(n) || n < 0) return 0;
  return Math.round(n * 100);
}

export function fromCents(cents?: number | null) {
  if (cents == null) return "";
  return (cents / 100).toFixed(2);
}
