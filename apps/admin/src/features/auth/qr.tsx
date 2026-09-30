import QRCode from "qrcode";
import { useEffect, useState } from "react";
import { Skeleton } from "@/components/ui/skeleton";

/** A QR code for text, drawn as a data: image (allowed by the page's CSP). */
export function QR({ text, label, size = 176 }: { text: string; label: string; size?: number }) {
  const [src, setSrc] = useState<string>();
  useEffect(() => {
    let live = true;
    QRCode.toDataURL(text, { margin: 1, width: size * 2, errorCorrectionLevel: "M" })
      .then((url) => live && setSrc(url))
      .catch(() => live && setSrc(undefined));
    return () => {
      live = false;
    };
  }, [text, size]);
  if (!src) return <Skeleton className="rounded-xl" style={{ width: size, height: size }} />;
  return (
    <img src={src} alt={label} width={size} height={size} className="rounded-xl bg-white p-2" />
  );
}
