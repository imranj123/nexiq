import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useSyncExternalStore } from "react";
import { ok } from "./queries";
import { uploadErrorMessage, uploadMedia, type UploadOptions } from "./upload";

// Uploads outlive the page that started them: they sit in a store for the
// whole console, so moving between pages doesn't drop them.

export type UploadJob = {
  key: number;
  file: File;
  name: string;
  folderId?: string;
  sent: number;
  state: "sending" | "failed";
  error?: string;
  abort: AbortController;
};

type Listener = () => void;

let jobs: UploadJob[] = [];
let nextKey = 1;
const listeners = new Set<Listener>();

function set(next: UploadJob[]) {
  jobs = next;
  for (const l of listeners) l();
}
const update = (key: number, change: Partial<UploadJob>) =>
  set(jobs.map((j) => (j.key === key ? { ...j, ...change } : j)));
const remove = (key: number) => set(jobs.filter((j) => j.key !== key));

/** Tests replace how parts travel. */
export const uploadConfig: { putPart?: UploadOptions["putPart"] } = {};

/** The name a file gets in the library: its own, without the extension. */
export const mediaName = (file: File) => file.name.replace(/\.[^.]+$/, "").slice(0, 200) || "Media";

function run(job: UploadJob, refresh: () => void) {
  void uploadMedia(job.file, {
    name: job.name,
    folderId: job.folderId,
    signal: job.abort.signal,
    putPart: uploadConfig.putPart,
    onProgress: (sent) => update(job.key, { sent }),
  }).then(
    () => {
      remove(job.key);
      refresh();
    },
    (e: unknown) => {
      const error = uploadErrorMessage(e);
      if (error === null) remove(job.key);
      else update(job.key, { state: "failed", error });
      refresh();
    },
  );
  // The library shows it as uploading once the API has it.
  setTimeout(refresh, 500);
}

export function useUploads() {
  const qc = useQueryClient();
  const list = useSyncExternalStore(
    (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    () => jobs,
  );
  const refresh = () => void qc.invalidateQueries({ queryKey: ok.media });
  const sending = list.some((j) => j.state === "sending");
  useEffect(() => {
    if (!sending) return;
    // Leaving the console would drop what is still on its way.
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [sending]);
  return {
    jobs: list,
    start(files: File[], folderId?: string) {
      const added = files.map((file): UploadJob => ({
        key: nextKey++,
        file,
        name: mediaName(file),
        folderId,
        sent: 0,
        state: "sending",
        abort: new AbortController(),
      }));
      set([...jobs, ...added]);
      for (const j of added) run(j, refresh);
    },
    cancel: (job: UploadJob) => job.abort.abort(),
    retry(job: UploadJob) {
      const again = {
        ...job,
        sent: 0,
        state: "sending" as const,
        error: undefined,
        abort: new AbortController(),
      };
      set(jobs.map((j) => (j.key === job.key ? again : j)));
      run(again, refresh);
    },
    dismiss: (job: UploadJob) => remove(job.key),
  };
}

/** Test hook: forget every upload. */
export function resetUploads() {
  for (const j of jobs) j.abort.abort();
  set([]);
}

const MEDIA_TYPES = /^(image|video)\//;
const MEDIA_EXT = /\.(jpe?g|png|webp|gif|mp4|m4v|mov|webm|mkv)$/i;

/** The files screens might show; the media worker has the final say. */
export const mediaFiles = (files: FileList | File[] | null | undefined) =>
  Array.from(files ?? []).filter((f) => MEDIA_TYPES.test(f.type) || MEDIA_EXT.test(f.name));
