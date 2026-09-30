import { ApiError, client, unwrap, type Schemas } from "@/api/client";
import { uploadInParts, UploadCancelled, type PartUploadOptions } from "@/lib/multipart";

export { PartError, UploadCancelled, xhrPutPart, type PutPart } from "@/lib/multipart";

// Uploads a file straight to the media bucket in parts: the API hands out a
// signed URL per part, the browser PUTs each (four at a time), and the API
// checks the parts' sizes and checksums (ETags) before the media worker
// takes the file. Nothing passes through the API's own servers.

export type UploadOptions = PartUploadOptions & {
  name: string;
  folderId?: string;
};

/** A file's type, or one from its extension when the browser has none. */
export function contentType(file: File): string {
  if (file.type) return file.type;
  const ext = file.name.split(".").pop()?.toLowerCase();
  const known: Record<string, string> = {
    mp4: "video/mp4",
    m4v: "video/mp4",
    mov: "video/quicktime",
    webm: "video/webm",
    mkv: "video/x-matroska",
    jpg: "image/jpeg",
    jpeg: "image/jpeg",
    png: "image/png",
    webp: "image/webp",
    gif: "image/gif",
  };
  return (ext && known[ext]) || "application/octet-stream";
}

/**
 * Uploads file as a new media asset and returns it, still processing. On
 * failure or cancel the upload is aborted so its parts don't linger.
 */
export async function uploadMedia(file: File, opts: UploadOptions): Promise<Schemas["MediaAsset"]> {
  return uploadInParts(
    file,
    {
      start: () =>
        unwrap(
          client.POST("/v1/media/uploads", {
            body: {
              name: opts.name,
              content_type: contentType(file),
              size: file.size,
              folder_id: opts.folderId,
            },
          }),
        ),
      sign: (id, from, to) =>
        unwrap(
          client.POST("/v1/media/uploads/{id}/parts", {
            params: { path: { id } },
            body: { from, to },
          }),
        ),
      complete: (id, parts) =>
        unwrap(
          client.POST("/v1/media/uploads/{id}/complete", {
            params: { path: { id } },
            body: { parts },
          }),
        ),
      abort: (id) => client.DELETE("/v1/media/uploads/{id}", { params: { path: { id } } }),
    },
    opts,
  );
}

/** Whether an error is worth showing (a cancel is not). */
export function uploadErrorMessage(e: unknown): string | null {
  if (e instanceof UploadCancelled) return null;
  if (e instanceof ApiError && e.code === "quota_exceeded") {
    return "Your library is full. Delete media you no longer use, or upgrade your plan.";
  }
  return e instanceof Error ? e.message : "The upload failed.";
}
