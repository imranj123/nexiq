import { useCallback, useMemo, useState } from "react";
import { useRouter } from "expo-router";
import { createLayout, duplicateLayout, listLayouts, type Layout } from "@/lib/api";
import {
  M3Empty,
  M3Fab,
  M3Loading,
  M3Picker,
  M3Row,
  M3Screen,
  M3Section,
  M3ZonePreview,
} from "@/components/m3";
import { useRefresh } from "@/components/m3/use-refresh";
import { useLiveRefresh } from "@/lib/live-refresh";
import { isCached, useCached } from "@/lib/screen-cache";

/** Stands for "start from nothing" in the new-layout sheet. */
const BLANK = "__blank__";

export default function LayoutsScreen() {
  const router = useRouter();
  const [layouts, setLayouts] = useCached<Layout[]>("layouts", []);
  // Opens on what it last showed, and refreshes behind it.
  const [loading, setLoading] = useState(() => !isCached("layouts"));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [picking, setPicking] = useState(false);

  const load = useCallback(async () => {
    setError("");
    try {
      setLayouts(await listLayouts());
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load layouts");
    } finally {
      setLoading(false);
    }
  }, [setLayouts]);

  const { refreshing, onRefresh } = useRefresh(load);

  useLiveRefresh(load, 5_000);

  const templates = useMemo(() => layouts.filter((l) => l.is_template), [layouts]);
  const custom = useMemo(() => layouts.filter((l) => !l.is_template), [layouts]);

  async function startFromTemplate(layout: Layout) {
    setBusy(true);
    setError("");
    try {
      const copy = await duplicateLayout(layout.id);
      router.push(`/(app)/layouts/${copy.id}` as never);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Duplicate failed");
    } finally {
      setBusy(false);
    }
  }

  async function createBlank() {
    setBusy(true);
    setError("");
    try {
      const layout = await createLayout({ name: "New layout", template: "fullscreen" });
      router.push(`/(app)/layouts/${layout.id}` as never);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Create failed");
    } finally {
      setBusy(false);
    }
  }

  function renderGroup(group: Layout[], isTemplate: boolean) {
    return group.map((layout, index) => (
      <M3Row
        key={layout.id}
        index={index}
        count={group.length}
        title={layout.name}
        meta={`${(layout.zones || []).length} zones · ${layout.template}`}
        caption={isTemplate ? "Tap to start from this template" : undefined}
        media={<M3ZonePreview zones={layout.zones || []} />}
        onPress={() =>
          isTemplate
            ? void startFromTemplate(layout)
            : router.push(`/(app)/layouts/${layout.id}` as never)
        }
      />
    ));
  }

  return (
    <M3Screen
      snackbar={{
        message: error,
        actionLabel: "Retry",
        onAction: load,
        onDismiss: () => setError(""),
      }}
      title="Layouts"
      subtitle="Templates and zone content"
      onBack={router.back}
      busy={busy}
      refreshing={refreshing}
      onRefresh={onRefresh}
      sheet={
        <M3Picker
          visible={picking}
          title="Start a new layout"
          options={[
            // Not `null`: this sheet picks what to *create*, so nothing should
            // read as already chosen, and `value={null}` would tick Blank.
            { id: BLANK, label: "Blank", meta: "One fullscreen zone" },
            ...templates.map((layout) => ({
              id: layout.id,
              label: layout.name,
              meta: `${(layout.zones || []).length} zones`,
            })),
          ]}
          value={null}
          onChange={(id) => {
            setPicking(false);
            const template = templates.find((layout) => layout.id === id);
            void (template ? startFromTemplate(template) : createBlank());
          }}
          onDismiss={() => setPicking(false)}
          icon={require("@/assets/icons/dashboard.xml")}
          emptyTitle="No templates"
          emptyBody="No templates have been seeded yet."
        />
      }
      fab={
        <M3Fab
          label="New layout"
          icon={require("@/assets/icons/add.xml")}
          onPress={() => setPicking(true)}
        />
      }
    >

      {loading ? (
        <M3Loading label="Loading layouts…" />
      ) : (
        <>
          <M3Section label="Default templates" />
          {templates.length === 0 ? (
            <M3Empty
              icon={require("@/assets/icons/dashboard.xml")}
              title="No templates"
              body="No templates have been seeded yet."
            />
          ) : (
            renderGroup(templates, true)
          )}

          <M3Section label="My layouts" />
          {custom.length === 0 ? (
            <M3Empty
              title="No layouts yet"
              icon={require("@/assets/icons/dashboard.xml")}
              body="Start from a template above, or create a blank layout."
            />
          ) : (
            renderGroup(custom, false)
          )}
        </>
      )}
    </M3Screen>
  );
}
