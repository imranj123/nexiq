import { RotateCw, Upload, X } from "lucide-react";
import { useState, type DragEvent, type ReactNode } from "react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Progress } from "@/components/ui/progress";
import { formatBytes } from "@/lib/format";
import { cn } from "@/lib/utils";
import { mediaFiles, type useUploads } from "./upload-store";

/** What is on its way to the library, with progress and cancel. */
export function UploadTray({ uploads }: { uploads: ReturnType<typeof useUploads> }) {
  if (uploads.jobs.length === 0) return null;
  return (
    <Card role="region" aria-label="Uploads">
      <CardHeader>
        <CardTitle className="text-base">Uploads</CardTitle>
      </CardHeader>
      <CardContent>
        <ul className="grid gap-3">
          {uploads.jobs.map((j) => {
            const pct = j.file.size ? Math.round((j.sent / j.file.size) * 100) : 100;
            return (
              <li key={j.key} className="grid gap-1.5">
                <div className="flex items-center gap-2 text-sm">
                  <span className="min-w-0 flex-1 truncate font-medium" title={j.file.name}>
                    {j.name}
                  </span>
                  <span className="text-xs text-muted-foreground tabular-nums">
                    {j.state === "failed"
                      ? "Failed"
                      : `${formatBytes(j.sent)} of ${formatBytes(j.file.size)}`}
                  </span>
                  {j.state === "failed" ? (
                    <>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={`Retry ${j.name}`}
                        onClick={() => uploads.retry(j)}
                      >
                        <RotateCw />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={`Dismiss ${j.name}`}
                        onClick={() => uploads.dismiss(j)}
                      >
                        <X />
                      </Button>
                    </>
                  ) : (
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={`Cancel ${j.name}`}
                      onClick={() => uploads.cancel(j)}
                    >
                      <X />
                    </Button>
                  )}
                </div>
                {j.state === "failed" ? (
                  <p className="text-xs text-destructive">{j.error}</p>
                ) : (
                  <Progress value={pct} aria-label={`${j.name} uploaded`} />
                )}
              </li>
            );
          })}
        </ul>
      </CardContent>
    </Card>
  );
}

/** Where files are dropped or chosen. */
export function DropZone({
  onFiles,
  children,
}: {
  onFiles: (files: File[]) => void;
  children?: ReactNode;
}) {
  const [over, setOver] = useState(false);
  const drop = (e: DragEvent) => {
    e.preventDefault();
    setOver(false);
    const files = mediaFiles(e.dataTransfer.files);
    if (files.length) onFiles(files);
  };
  return (
    <label
      htmlFor="media-files"
      onDragOver={(e) => {
        e.preventDefault();
        setOver(true);
      }}
      onDragLeave={() => setOver(false)}
      onDrop={drop}
      className={cn(
        "flex cursor-pointer flex-col items-center gap-2 rounded-xl border border-dashed p-8 text-center text-sm text-muted-foreground transition-colors hover:bg-muted/40",
        over && "border-primary bg-primary/10 text-foreground",
      )}
    >
      <Upload className="size-6" />
      {children ?? "Drop images and videos here, or choose files"}
      <input
        id="media-files"
        type="file"
        multiple
        accept="image/*,video/*"
        className="sr-only"
        onChange={(e) => {
          const files = mediaFiles(e.target.files);
          e.target.value = "";
          if (files.length) onFiles(files);
        }}
      />
    </label>
  );
}
