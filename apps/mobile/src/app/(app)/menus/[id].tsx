import { usePaletteRevision } from "@/theme/palette-revision";
import { Fragment, useCallback, useMemo, useRef, useState } from "react";
import { useLocalSearchParams, useRouter } from "expo-router";
import { M3Chip, M3ChipRow, M3Fab, M3PromptDialog, M3Row, M3Screen, M3Section, M3Skeleton, M3Toggle } from "@/components/m3";
import { M3Field } from "@/components/m3/fields";
import { useRefresh } from "@/components/m3/use-refresh";
import { useAuth } from "@/lib/auth";
import {
  clearProductOffer,
  getMenu,
  getProduct,
  publishMenu,
  setProductOffer,
  setProductSoldOut,
  type Menu,
  type MenuItem,
  ApiError,
  isConflict,
} from "@/lib/api";
import { menuPublishable, menuStateLabel } from "@/lib/menu-state";
import { useLiveRefresh } from "@/lib/live-refresh";
import { atLeast } from "@/lib/playlist";
import { isCached, useCached } from "@/lib/screen-cache";

function money(cents: number, currency: string) {
  const text = (cents / 100).toFixed(2);
  if (currency === "GBP") return `£${text}`;
  if (currency === "USD") return `$${text}`;
  return `${text} ${currency}`;
}

/** "Lunch 20" or "20" is a percent off. Blank clears the offer. */
function parseOffer(text: string): { label: string; amount: number } | "clear" | null {
  const raw = text.trim();
  if (!raw) return "clear";
  const match = raw.match(/^(.*?)(\d+)\s*%?$/);
  if (!match) return null;
  const amount = Number(match[2]);
  if (amount < 1 || amount > 100) return null;
  return { label: match[1].trim() || "Offer", amount };
}

/** One menu: sold out, offers, publish, sections, go live. */
export default function MenuScreen() {
  usePaletteRevision();
  const { id } = useLocalSearchParams<{ id: string }>();
  const router = useRouter();
  const { session } = useAuth();
  const publisher = atLeast(session?.role, "publisher");
  const editor = atLeast(session?.role, "editor");
  const [menu, setMenu] = useCached<Menu | null>(`menu:${id}`, null);
  // Opens on what it last showed, and refreshes behind it.
  const [loading, setLoading] = useState(() => !isCached(`menu:${id}`));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [offerFor, setOfferFor] = useState<MenuItem | null>(null);
  // One change at a time: a second tap while one is saving is ignored.
  const saving = useRef(false);
  // A long menu: find an item by name or offer, look at one section at a
  // time, or only at what is (or isn't) sold out.
  const [query, setQuery] = useState("");
  const [only, setOnly] = useState<string | null>(null);
  const [status, setStatus] = useState<"all" | "available" | "sold">("all");
  const shown = useMemo(() => {
    const q = query.trim().toLowerCase();
    return (menu?.sections ?? [])
      .filter((section) => only === null || section.name === only)
      .map((section) => ({
        ...section,
        items: section.items.filter(
          (item) =>
            (status === "all" || (status === "sold" ? item.sold_out : !item.sold_out)) &&
            (!q || `${item.name || item.product_id} ${item.offer?.label ?? ""}`.toLowerCase().includes(q)),
        ),
      }))
      .filter((section) => section.items.length > 0);
  }, [menu, query, only, status]);
  const items = (menu?.sections ?? []).flatMap((section) => section.items);
  const soldOut = items.filter((item) => item.sold_out).length;

  const load = useCallback(async () => {
    if (!id) return;
    setError("");
    try {
      setMenu(await getMenu(id));
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load the menu");
    } finally {
      setLoading(false);
    }
  }, [id, setMenu]);

  const { refreshing, onRefresh } = useRefresh(load);
  useLiveRefresh(load, 5_000);

  async function toggleSoldOut(item: MenuItem) {
    if (saving.current) return;
    saving.current = true;
    // What the row asked for, not a flip of whatever the product says now: a
    // change that already landed elsewhere isn't undone.
    const target = !item.sold_out;
    setBusy(true);
    setError("");
    try {
      const product = await getProduct(item.product_id);
      if (product.sold_out !== target) await setProductSoldOut(product.id, target, product.version);
      await load();
    } catch (err) {
      if (err instanceof ApiError && err.status === 403) {
        setError("You don't have permission to change sold-out status.");
      } else {
        setError(err instanceof Error ? err.message : "Couldn't update that item");
      }
    } finally {
      saving.current = false;
      setBusy(false);
    }
  }

  async function applyOffer(text: string) {
    if (saving.current) return;
    const item = offerFor;
    setOfferFor(null);
    if (!item) return;
    const parsed = parseOffer(text);
    if (parsed === null) {
      setError("Use a percent from 1 to 100, for example Lunch 20.");
      return;
    }
    saving.current = true;
    setBusy(true);
    setError("");
    try {
      if (parsed === "clear") await clearProductOffer(item.product_id);
      else await setProductOffer(item.product_id, { label: parsed.label, kind: "percent", amount: parsed.amount });
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't update the offer");
    } finally {
      saving.current = false;
      setBusy(false);
    }
  }

  async function publish() {
    if (!menu || !publisher) return;
    setBusy(true);
    setError("");
    try {
      setMenu(await publishMenu(menu.id, menu.version));
    } catch (err) {
      if (isConflict(err)) setError("Someone else changed this menu. Reload and try again.");
      else if (err instanceof ApiError && err.status === 403) {
        setError("You need publisher access to publish.");
      } else {
        setError(err instanceof Error ? err.message : "Publish failed");
      }
    } finally {
      setBusy(false);
    }
  }

  const state = menu ? menuStateLabel(menu) : "";
  const canPublish = menu ? menuPublishable(menu, false) : false;

  return (
    <M3Screen
      title={menu?.name ?? "Menu"}
      subtitle={
        menu
          ? [state, `${items.length} item${items.length === 1 ? "" : "s"}`, soldOut ? `${soldOut} sold out` : null]
              .filter(Boolean)
              .join(" · ")
          : undefined
      }
      onBack={router.back}
      busy={busy}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message: error, actionLabel: "Retry", onAction: load, onDismiss: () => setError("") }}
      // Publishing is what this screen is for, when there's something to publish.
      fab={
        publisher && canPublish && !loading ? (
          <M3Fab label="Publish menu" icon={require("@/assets/icons/send.xml")} onPress={() => void publish()} />
        ) : undefined
      }
      dialog={
        <M3PromptDialog
          visible={!!offerFor}
          title="Offer"
          message="A percent off, such as Lunch 20. Leave it blank to clear the offer."
          label="Offer"
          optional
          initialValue={offerFor?.offer?.kind === "percent" ? `${offerFor.offer.label} ${offerFor.offer.amount}` : ""}
          confirmLabel="Save"
          onConfirm={(text) => void applyOffer(text)}
          onDismiss={() => setOfferFor(null)}
        />
      }
    >
      {loading ? (
        <M3Skeleton variant="detail" />
      ) : (
        <>
          {/* Where the menu goes next: rows, the way More lists its places. */}
          {editor ? (
            <M3Row
              index={0}
              count={publisher ? 2 : 1}
              title="Sections"
              meta="Group and order the items"
              leadingIcon={require("@/assets/icons/dashboard.xml")}
              onPress={() => router.push({ pathname: "/(app)/menus/sections", params: { id } })}
            />
          ) : null}
          {publisher ? (
            <M3Row
              index={editor ? 1 : 0}
              count={editor ? 2 : 1}
              title="Show on screens"
              meta="Choose the screens that show this menu"
              leadingIcon={require("@/assets/icons/cast.xml")}
              onPress={() => router.push({ pathname: "/(app)/menus/go-live", params: { id } })}
            />
          ) : null}
          {items.length > 8 ? (
            <M3Field label="Find an item" initialValue={query} onChangeText={setQuery} />
          ) : null}
          {items.length > 8 ? (
            <M3ChipRow>
              <M3Chip label="All" selected={status === "all"} onPress={() => setStatus("all")} />
              <M3Chip label="Available" selected={status === "available"} onPress={() => setStatus(status === "available" ? "all" : "available")} />
              <M3Chip label={`Sold out · ${soldOut}`} selected={status === "sold"} onPress={() => setStatus(status === "sold" ? "all" : "sold")} />
            </M3ChipRow>
          ) : null}
          {(menu?.sections.length ?? 0) > 1 ? (
            <M3ChipRow>
              <M3Chip label="All" selected={only === null} onPress={() => setOnly(null)} />
              {menu?.sections.map((section) => (
                <M3Chip
                  key={section.name}
                  label={section.name}
                  selected={only === section.name}
                  onPress={() => setOnly(only === section.name ? null : section.name)}
                />
              ))}
            </M3ChipRow>
          ) : null}
          {shown.map((section) => (
            // A Fragment, not a View: a raw React Native view inside the
            // screen's Compose list was re-attached on the way back, and crashed.
            <Fragment key={section.name}>
              <M3Section label={`${section.name} · ${section.items.length}`} />
              {section.items.map((item, index) => (
                <M3Row
                  key={item.id || `${item.product_id}-${index}`}
                  index={index}
                  count={section.items.length}
                  title={item.name || item.product_id}
                  meta={`${money(item.price_cents ?? 0, item.currency || "GBP")}${item.offer ? ` · ${item.offer.label || "Offer"}` : ""}`}
                  badge={item.sold_out ? { label: "Sold out", tone: "warning" } : undefined}
                  // Available or not, one tap at the row's end; the row itself
                  // opens its offer.
                  trailing={
                    editor ? (
                      <M3Toggle
                        label={`${item.name || item.product_id} available`}
                        value={!item.sold_out}
                        onChange={() => void toggleSoldOut(item)}
                      />
                    ) : undefined
                  }
                  onPress={editor ? () => setOfferFor(item) : undefined}
                />
              ))}
            </Fragment>
          ))}
          {query && !shown.length ? <M3Section label={`Nothing called “${query.trim()}”`} /> : null}
          {!query && status !== "all" && !shown.length ? (
            <M3Section label={status === "sold" ? "Nothing is sold out" : "Everything is sold out"} />
          ) : null}
        </>
      )}
    </M3Screen>
  );
}
