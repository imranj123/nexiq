import { usePaletteRevision } from "@/theme/palette-revision";
import { useCallback, useState } from "react";
import { useRouter } from "expo-router";
import { M3Empty, M3Fab, M3PromptDialog, M3Row, M3Screen, M3Skeleton } from "@/components/m3";
import { useRefresh } from "@/components/m3/use-refresh";
import { useAuth } from "@/lib/auth";
import { createMenu, listMenus, type Menu, ApiError, isConflict } from "@/lib/api";
import { menuStateLabel } from "@/lib/menu-state";
import { useLiveRefresh } from "@/lib/live-refresh";
import { atLeast } from "@/lib/playlist";
import { isCached, useCached } from "@/lib/screen-cache";

/** Menus the organization publishes to screens. */
export default function MenusScreen() {
  usePaletteRevision();
  const router = useRouter();
  const { session } = useAuth();
  const editor = atLeast(session?.role, "editor");
  const [menus, setMenus] = useCached<Menu[]>("menus", []);
  // Opens on what it last showed, and refreshes behind it.
  const [loading, setLoading] = useState(() => !isCached("menus"));
  const [error, setError] = useState("");
  const [creating, setCreating] = useState(false);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    setError("");
    try {
      setMenus(await listMenus());
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load menus");
    } finally {
      setLoading(false);
    }
  }, [setMenus]);

  const { refreshing, onRefresh } = useRefresh(load);
  useLiveRefresh(load, 5_000);

  async function addMenu(name: string) {
    setCreating(false);
    if (!editor || !name.trim()) return;
    setBusy(true);
    setError("");
    try {
      const menu = await createMenu(name);
      await load();
      router.push(`/(app)/menus/${menu.id}` as never);
    } catch (err) {
      if (err instanceof ApiError && err.status === 403) {
        setError("You don't have permission to create menus.");
      } else {
        setError(err instanceof Error ? err.message : "Couldn't create menu");
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <M3Screen
      title="Menus"
      subtitle="Sold out, publish, and show on screens"
      onBack={router.back}
      busy={busy}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message: error, actionLabel: "Retry", onAction: load, onDismiss: () => setError("") }}
      // Making a menu is this screen's main action, so it's the FAB.
      fab={
        editor ? (
          <M3Fab label="New menu" icon={require("@/assets/icons/add.xml")} onPress={() => setCreating(true)} />
        ) : undefined
      }
      dialog={
        <M3PromptDialog
          visible={creating}
          title="New menu"
          label="Name"
          confirmLabel="Create"
          onConfirm={(text) => void addMenu(text)}
          onDismiss={() => setCreating(false)}
        />
      }
    >
      {loading ? (
        <M3Skeleton variant="rows" />
      ) : menus.length === 0 ? (
        <M3Empty
          icon={require("@/assets/icons/widgets.xml")}
          title="No menus yet"
          body={editor ? "Create a menu here or in Admin." : "Ask an editor to add a menu in Admin."}
        />
      ) : (
        menus.map((menu, index) => {
          const label = menuStateLabel(menu);
          return (
            <M3Row
              key={menu.id}
              index={index}
              count={menus.length}
              title={menu.name}
              meta={label}
              leadingIcon={require("@/assets/icons/widgets.xml")}
              badge={{
                label,
                tone: label === "Published" ? "positive" : label === "Draft" ? "neutral" : "warning",
              }}
              onPress={() => router.push(`/(app)/menus/${menu.id}` as never)}
            />
          );
        })
      )}
    </M3Screen>
  );
}
