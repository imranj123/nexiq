import { useCallback, useState } from "react";
import { useLocalSearchParams, useRouter } from "expo-router";
import { M3Button, M3PromptDialog, M3Row, M3Screen, M3Section, M3Skeleton } from "@/components/m3";
import { useRefresh } from "@/components/m3/use-refresh";
import { useAuth } from "@/lib/auth";
import { getMenu, updateMenu, type Menu } from "@/lib/api";
import { useLiveRefresh } from "@/lib/live-refresh";
import { atLeast } from "@/lib/playlist";
import { isConflict, ApiError } from "@/lib/api";
import { cached, isCached, useCached } from "@/lib/screen-cache";

type DraftSection = { name: string; items: { product_id: string }[] };

/** Edit menu sections (names and membership) via Cloud PATCH. */
export default function MenuSectionsScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const router = useRouter();
  const { session } = useAuth();
  const editor = atLeast(session?.role, "editor");
  // Opens on the menu as it was last saved, and refreshes behind it. Only the
  // saved copy is cached: the draft made here never is.
  const [menu, setMenu] = useCached<Menu | null>(`menu:${id}`, null);
  const [sections, setSections] = useState<DraftSection[]>(() => draftOf(cached<Menu>(`menu:${id}`)));
  const [version, setVersion] = useState(() => cached<Menu>(`menu:${id}`)?.version ?? 0);
  const [loading, setLoading] = useState(() => !isCached(`menu:${id}`));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [renameIndex, setRenameIndex] = useState<number | null>(null);

  const load = useCallback(async () => {
    if (!id) return;
    setError("");
    try {
      const m = await getMenu(id);
      setMenu(m);
      setVersion(m.version);
      setSections(draftOf(m));
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load menu");
    } finally {
      setLoading(false);
    }
  }, [id, setMenu]);

  const { refreshing, onRefresh } = useRefresh(load);
  useLiveRefresh(load, 8_000);

  async function save(next: DraftSection[]) {
    if (!id || !editor) return;
    setBusy(true);
    setError("");
    try {
      const saved = await updateMenu(
        id,
        {
          sections: next.map((s) => ({
            name: s.name.trim() || "Section",
            items: s.items.map((it) => ({ product_id: it.product_id })),
          })),
        },
        version,
      );
      setMenu(saved);
      setVersion(saved.version);
      setSections(
        saved.sections.map((s) => ({
          name: s.name,
          items: s.items.map((it) => ({ product_id: it.product_id })),
        })),
      );
    } catch (err) {
      if (isConflict(err)) setError("Someone else changed this menu. Reload and try again.");
      else if (err instanceof ApiError && err.status === 403) {
        setError("You don't have permission to edit this menu.");
      } else {
        setError(err instanceof Error ? err.message : "Save failed");
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <M3Screen
      title="Sections"
      subtitle={menu?.name}
      onBack={router.back}
      busy={busy}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message: error, actionLabel: "Retry", onAction: load, onDismiss: () => setError("") }}
      dialog={
        <M3PromptDialog
          visible={renameIndex != null}
          title="Section name"
          label="Name"
          confirmLabel="Save"
          onConfirm={(text) => {
            const i = renameIndex;
            setRenameIndex(null);
            if (i == null) return;
            const next = sections.map((s, idx) => (idx === i ? { ...s, name: text.trim() || s.name } : s));
            setSections(next);
            void save(next);
          }}
          onDismiss={() => setRenameIndex(null)}
        />
      }
    >
      {loading ? (
        <M3Skeleton variant="rows" />
      ) : (
        <>
          {sections.map((section, index) => (
            <M3Row
              key={`${section.name}-${index}`}
              index={index}
              count={sections.length}
              title={section.name}
              meta={`${section.items.length} item${section.items.length === 1 ? "" : "s"}`}
              onPress={editor ? () => setRenameIndex(index) : undefined}
            />
          ))}
          {editor ? (
            <M3Button
              title="Add section"
              variant="outlined"
              onPress={() => {
                const next = [...sections, { name: "New section", items: [] }];
                setSections(next);
                void save(next);
              }}
            />
          ) : null}
          <M3Section label="Reorder sections and assign products in Admin for now." />
        </>
      )}
    </M3Screen>
  );
}

/** The sections of a saved menu, as a draft to edit. */
function draftOf(m: Menu | undefined): DraftSection[] {
  return (m?.sections ?? []).map((s) => ({
    name: s.name,
    items: s.items.map((it) => ({ product_id: it.product_id })),
  }));
}
