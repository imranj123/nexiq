import { usePaletteRevision } from "@/theme/palette-revision";
import { useCallback, useMemo, useRef, useState } from "react";
import { useRouter } from "expo-router";
import { createLayout, duplicateLayout, listLayouts, type Layout } from "@/lib/api";
import { LayoutsView } from "@/components/layouts-view";
import { M3Picker } from "@/components/m3";
import { useRefresh } from "@/components/m3/use-refresh";
import { useLiveRefresh } from "@/lib/live-refresh";
import { isCached, useCached } from "@/lib/screen-cache";

/** Stands for "start from nothing" in the new-layout sheet. */
const BLANK = "__blank__";

export default function LayoutsScreen() {
  usePaletteRevision();
  const router = useRouter();
  const [layouts, setLayouts] = useCached<Layout[]>("layouts", []);
  // Opens on what it last showed, and refreshes behind it.
  const [loading, setLoading] = useState(() => !isCached("layouts"));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [picking, setPicking] = useState(false);
  const [tab, setTab] = useState("mine");
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(0);
  const creating = useRef(false);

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
    if (creating.current) return;
    creating.current = true;
    setBusy(true);
    setError("");
    try {
      const copy = await duplicateLayout(layout.id);
      router.push(`/(app)/layouts/${copy.id}` as never);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Duplicate failed");
    } finally {
      creating.current = false;
      setBusy(false);
    }
  }

  async function createBlank() {
    if (creating.current) return;
    creating.current = true;
    setBusy(true);
    setError("");
    try {
      const layout = await createLayout({ name: "New layout", template: "fullscreen" });
      router.push(`/(app)/layouts/${layout.id}` as never);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Create failed");
    } finally {
      creating.current = false;
      setBusy(false);
    }
  }

  const group = tab === "mine" ? custom : templates;
  const matches = group.filter((layout) => `${layout.name} ${layout.template}`.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase()));
  const pages = Math.max(1, Math.ceil(matches.length / 20));
  const currentPage = Math.min(page, pages - 1);
  const visible = matches.slice(currentPage * 20, (currentPage + 1) * 20);

  return (
    <LayoutsView
      loading={loading}
      busy={busy}
      error={error}
      refreshing={refreshing}
      onRefresh={onRefresh}
      onRetry={load}
      onDismissError={() => setError("")}
      onBack={router.back}
      tab={tab}
      onTab={(value) => { setTab(value); setPage(0); }}
      query={query}
      onQuery={(value) => { setQuery(value); setPage(0); }}
      customCount={custom.length}
      templateCount={templates.length}
      visible={visible}
      matches={matches}
      isTemplate={tab === "templates"}
      page={currentPage}
      pages={pages}
      onPage={setPage}
      onOpen={(layout) => {
        if (busy) return;
        if (tab === "templates") void startFromTemplate(layout);
        else router.push(`/(app)/layouts/${layout.id}` as never);
      }}
      onNew={() => setPicking(true)}
      sheet={
        <M3Picker
          visible={picking}
          title="Start a new layout"
          options={[
            { id: BLANK, label: "Blank", meta: "One fullscreen zone" },
            ...templates.map((layout) => ({ id: layout.id, label: layout.name, meta: `${(layout.zones || []).length} zones` })),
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
    />
  );
}
