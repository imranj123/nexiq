import { Film, Image as ImageIcon } from "lucide-react";
import { useState } from "react";
import type { Schemas } from "@/api/client";
import { mediaBusy } from "@/lib/media";
import { cn } from "@/lib/utils";

type Media = Pick<Schemas["MediaAsset"], "kind" | "url" | "thumbnail_url" | "status">;

/**
 * A picture of the media: its thumbnail (videos get one at 1 s), the image
 * itself for media from before thumbnails, else an icon.
 */
export function MediaThumb({ item, iconClassName }: { item: Media; iconClassName?: string }) {
  const [broken, setBroken] = useState(false);
  const src = item.thumbnail_url || (item.kind === "image" && !mediaBusy(item) ? item.url : "");
  if (src && !broken) {
    return (
      <img
        src={src}
        alt=""
        loading="lazy"
        className="size-full object-cover"
        onError={() => setBroken(true)}
      />
    );
  }
  const Icon = item.kind === "video" ? Film : ImageIcon;
  return (
    <div className="flex size-full items-center justify-center bg-muted text-muted-foreground">
      <Icon className={cn("size-8", iconClassName)} aria-hidden="true" />
    </div>
  );
}
