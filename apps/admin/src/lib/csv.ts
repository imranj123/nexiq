/** Serialises rows as RFC 4180 CSV, with a header from columns. */
export function toCSV<T>(
  rows: T[],
  columns: { header: string; value: (row: T) => unknown }[],
): string {
  const cell = (v: unknown) => {
    const s = v == null ? "" : String(v);
    // Leading =, +, -, @ would be read as a formula by spreadsheets.
    const safe = /^[=+\-@]/.test(s) ? `'${s}` : s;
    return /[",\n\r]/.test(safe) ? `"${safe.replaceAll('"', '""')}"` : safe;
  };
  const lines = [columns.map((c) => cell(c.header)).join(",")];
  for (const row of rows) lines.push(columns.map((c) => cell(c.value(row))).join(","));
  return lines.join("\r\n") + "\r\n";
}

/** Offers text as a file download. */
export function download(filename: string, text: string, type = "text/csv;charset=utf-8"): void {
  const url = URL.createObjectURL(new Blob([text], { type }));
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
