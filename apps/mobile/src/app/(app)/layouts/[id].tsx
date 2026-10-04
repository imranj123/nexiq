import { useCallback, useEffect, useState } from "react";
import { useLocalSearchParams, useRouter } from "expo-router";
import * as ImagePicker from "expo-image-picker";
import {
  getLayout,
  listMedia,
  listPlaylists,
  listWidgets,
  isConflict,
  updateLayout,
  type FitMode,
  type Layout,
  type MediaAsset,
  type Playlist,
  type Widget,
  type Zone,
} from "@/lib/api";
import { MediaUpload, pickedType } from "@/lib/media-upload";
import {
  M3Button,
  M3Empty,
  M3Fab,
  M3Loading,
  M3Picker,
  M3PickerRow,
  M3Screen,
  M3Section,
  M3ZonePreview,
} from "@/components/m3";
import { isCached, useCached } from "@/lib/screen-cache";

type ContentMode = "playlist" | "media" | "widget";

const CONTENT_MODES: { key: ContentMode; label: string }[] = [
  { key: "playlist", label: "Playlist" },
  { key: "media", label: "Media" },
  { key: "widget", label: "Widget" },
];

const FIT_MODES: { key: FitMode; label: string }[] = [
  { key: "contain", label: "Contain" },
  { key: "cover", label: "Cover" },
  { key: "fill", label: "Stretch" },
];

function zoneContentMode(zone: Zone): ContentMode {
  if (zone.zone_type === "widget" || zone.widget_id) return "widget";
  if (zone.media_id) return "media";
  return "playlist";
}

export default function LayoutDetailScreen() {
  const { id = "" } = useLocalSearchParams<{ id: string }>();
  const router = useRouter();
  const [layout, setLayout] = useCached<Layout | null>(`layout:${id}`, null);
  const [zones, setZones] = useCached<Zone[]>(`layout-zones:${id}`, []);
  const [playlists, setPlaylists] = useCached<Playlist[]>("playlists", []);
  const [media, setMedia] = useCached<MediaAsset[]>("media:assets", []);
  const [widgets, setWidgets] = useCached<Widget[]>("widgets", []);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  /**
   * What the operator said this zone should show, which is not always what its
   * ids say yet. `zoneContentMode` reads the mode back off whichever id is set,
   * so choosing "Media" for a zone with nothing assigned clears every id and
   * reads back as "Playlist" — the choice undoes itself before you can act on
   * it. Holding the intent here keeps the right list on screen until an asset
   * is picked; it is cleared whenever the selected zone changes.
   */
  const [modeChoice, setModeChoice] = useState<ContentMode | null>(null);
  // Opens on what it last showed, and refreshes behind it.
  const [loading, setLoading] = useState(() => !isCached(`layout:${id}`));
  const [saving, setSaving] = useState(false);
  const [picking, setPicking] = useState<"content" | "mode" | "fit" | null>(null);
  const [uploading, setUploading] = useState(false);
  const [error, setError] = useState("");

  const selected = zones.find((z) => z.id === selectedId) ?? null;
  const readOnly = !!layout?.is_template;

  const load = useCallback(async () => {
    if (!id) return;
    setError("");
    try {
      const [lay, pls, med, wdg] = await Promise.all([
        getLayout(id),
        listPlaylists(),
        listMedia(),
        listWidgets(),
      ]);
      setLayout(lay);
      setZones(lay.zones ?? []);
      setPlaylists(pls);
      setMedia(med);
      setWidgets(wdg);
      setSelectedId((cur) => cur ?? lay.zones?.[0]?.id ?? null);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load layout");
      setLayout(null);
    } finally {
      setLoading(false);
    }
  }, [id, setLayout, setZones, setPlaylists, setMedia, setWidgets]);

  useEffect(() => {
    void load();
  }, [load]);

  function patchZone(zoneId: string, patch: Partial<Zone>) {
    setZones((prev) => prev.map((z) => (z.id === zoneId ? { ...z, ...patch } : z)));
  }

  function setMode(zone: Zone, mode: ContentMode) {
    if (mode === "widget") {
      patchZone(zone.id, {
        zone_type: "widget",
        playlist_id: null,
        media_id: null,
        widget_id: zone.widget_id ?? widgets[0]?.id ?? null,
      });
    } else if (mode === "media") {
      patchZone(zone.id, {
        zone_type: "content",
        playlist_id: null,
        widget_id: null,
        media_id: zone.media_id ?? null,
      });
    } else {
      patchZone(zone.id, {
        zone_type: "content",
        media_id: null,
        widget_id: null,
        playlist_id: zone.playlist_id ?? null,
      });
    }
  }

  function zoneCaption(zoneId: string): string | undefined {
    const zone = zones.find((z) => z.id === zoneId);
    if (!zone) return undefined;
    if (zone.widget_id) {
      return widgets.find((w) => w.id === zone.widget_id)?.name ?? zone.widget_id;
    }
    if (zone.media_id) {
      return media.find((m) => m.id === zone.media_id)?.name ?? zone.media_id;
    }
    if (zone.playlist_id) {
      return playlists.find((p) => p.id === zone.playlist_id)?.name ?? zone.playlist_id;
    }
    return "Unassigned";
  }

  async function handleSave() {
    if (!id) return;
    setSaving(true);
    setError("");
    try {
      const updated = await updateLayout(id, { zones }, layout?.version);
      setLayout(updated);
      setZones(updated.zones ?? zones);
    } catch (err) {
      if (isConflict(err)) {
        // Someone else changed it since it was opened: show theirs.
        await load();
        setError("Someone else changed this layout, so yours wasn't saved. It now shows theirs.");
        return;
      }
      setError(err instanceof Error ? err.message : "Save failed");
    } finally {
      setSaving(false);
    }
  }

  async function uploadIntoZone(zone: Zone) {
    setError("");
    try {
      const perm = await ImagePicker.requestMediaLibraryPermissionsAsync();
      if (!perm.granted) {
        setError("Photo library permission is required");
        return;
      }
      const result = await ImagePicker.launchImageLibraryAsync({
        mediaTypes: ["images", "videos"],
        quality: 0.85,
      });
      if (result.canceled || !result.assets?.[0]) return;
      const asset = result.assets[0];
      const isVideo = asset.type === "video" || !!asset.duration;
      const fileName = asset.fileName || `zone_${Date.now()}.${isVideo ? "mp4" : "jpg"}`;

      setUploading(true);
      // Straight to storage in parts, from the file on disk.
      const created = await new MediaUpload(
        {
          uri: asset.uri,
          name: fileName.replace(/\.[^.]+$/, "").slice(0, 200) || "Media",
          contentType: pickedType(fileName, asset.mimeType, isVideo),
          size: asset.fileSize ?? undefined,
        },
        { tags: ["mobile", "zone"] },
      ).run();
      setMedia((prev) => [created, ...prev]);
      patchZone(zone.id, {
        zone_type: "content",
        media_id: created.id,
        playlist_id: null,
        widget_id: null,
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : "Upload failed");
    } finally {
      setUploading(false);
    }
  }

  if (loading) {
    return (
      <M3Screen title="Layout" onBack={router.back}>
        <M3Loading label="Loading layout…" />
      </M3Screen>
    );
  }

  if (!layout) {
    return (
      <M3Screen
        title="Layout"
        onBack={router.back}
        snackbar={{ message: error, actionLabel: "Retry", onAction: () => void load(), onDismiss: () => setError("") }}
      >
        <M3Empty
          icon={error ? require("@/assets/icons/wifi_off.xml") : require("@/assets/icons/dashboard.xml")}
          title={error ? "Can’t load this layout" : "Layout not found"}
          body={error ? "NEXIQ didn’t answer. Check your connection and try again." : "It may have been deleted."}
        />
      </M3Screen>
    );
  }

  const mode = selected ? (modeChoice ?? zoneContentMode(selected)) : "playlist";
  const modeLabel = CONTENT_MODES.find((item) => item.key === mode)?.label ?? "Content";

  // Options offered for the selected zone, in its current content mode.
  const options: { id: string | null; label: string }[] =
    mode === "playlist"
      ? [{ id: null, label: "None" }, ...playlists.map((p) => ({ id: p.id, label: p.name }))]
      : mode === "media"
        ? [
            { id: null, label: "None" },
            ...media.map((m) => ({ id: m.id, label: `${m.name} · ${m.kind}` })),
          ]
        : widgets.map((w) => ({ id: w.id, label: `${w.name} · ${w.type}` }));

  const currentOptionId =
    mode === "playlist"
      ? (selected?.playlist_id ?? null)
      : mode === "media"
        ? (selected?.media_id ?? null)
        : (selected?.widget_id ?? null);

  function chooseOption(optionId: string | null) {
    if (!selected) return;
    if (mode === "playlist") {
      patchZone(selected.id, {
        playlist_id: optionId,
        media_id: null,
        widget_id: null,
        zone_type: "content",
      });
    } else if (mode === "media") {
      patchZone(selected.id, {
        media_id: optionId,
        playlist_id: null,
        widget_id: null,
        zone_type: "content",
      });
    } else {
      patchZone(selected.id, {
        widget_id: optionId,
        playlist_id: null,
        media_id: null,
        zone_type: "widget",
      });
    }
  }

  return (
    <M3Screen
      title={layout.name}
      subtitle={`${layout.template}${readOnly ? " · template (read-only)" : ""}`}
      onBack={router.back}
      busy={saving || uploading}
      snackbar={{
        message: error,
        actionLabel: "Retry",
        onAction: load,
        onDismiss: () => setError(""),
      }}
      sheet={
        selected ? (
          <>
            <M3Picker
              visible={picking === "mode"}
              title="What this zone shows"
              options={CONTENT_MODES.map((item) => ({
                id: item.key,
                label: item.label,
              }))}
              value={mode}
              onChange={(key) => {
                if (!key) return;
                const next = key as ContentMode;
                setModeChoice(next);
                setMode(selected, next);
              }}
              onDismiss={() => setPicking(null)}
            />
            <M3Picker
              visible={picking === "fit"}
              title="How it fits the zone"
              options={FIT_MODES.map((item) => ({
                id: item.key,
                label: item.label,
              }))}
              value={selected.fit_mode || "contain"}
              onChange={(key) =>
                key &&
                patchZone(selected.id, {
                  fit_mode: key as (typeof FIT_MODES)[number]["key"],
                })
              }
              onDismiss={() => setPicking(null)}
            />
            <M3Picker
              visible={picking === "content"}
              title={modeLabel}
              options={options}
              value={currentOptionId}
              onChange={chooseOption}
              onDismiss={() => setPicking(null)}
              icon={require("@/assets/icons/widgets.xml")}
              emptyTitle="Nothing available"
              emptyBody="Upload media or create a playlist first."
            />
          </>
        ) : null
      }
      fab={
        readOnly ? undefined : (
          <M3Fab
            label="Save"
            icon={require("@/assets/icons/save.xml")}
            onPress={() => void handleSave()}
          />
        )
      }
    >

      <M3Section label="Zones · tap to edit" />
      <M3ZonePreview
        zones={zones}
        selectedId={selectedId}
        onSelect={(id) => {
          setModeChoice(null);
          setSelectedId(id);
        }}
        captionFor={zoneCaption}
      />

      {selected ? (
        <>
          <M3Section label={`Zone · ${selected.name}`} />
          <M3PickerRow
            label="Shows"
            value={CONTENT_MODES.find((item) => item.key === mode)?.label}
            onPress={() => setPicking("mode")}
            disabled={readOnly}
            index={0}
            count={3}
          />
          <M3PickerRow
            label="Fit"
            value={
              FIT_MODES.find(
                (item) => item.key === (selected.fit_mode || "contain"),
              )?.label
            }
            onPress={() => setPicking("fit")}
            disabled={readOnly}
            index={1}
            count={3}
          />
          <M3PickerRow
            label={modeLabel}
            value={options.find((option) => option.id === currentOptionId)?.label}
            placeholder="Nothing chosen"
            onPress={() => setPicking("content")}
            disabled={readOnly}
            index={2}
            count={3}
          />

          {mode === "media" && !readOnly ? (
            <M3Button
              title="Upload into this zone"
              variant="outlined"
              onPress={() => void uploadIntoZone(selected)}
            />
          ) : null}
        </>
      ) : null}

      {readOnly ? (
        <M3Empty
          icon={require("@/assets/icons/encrypted.xml")}
          title="Template"
          body="Duplicate this template from Layouts to edit its zone content."
        />
      ) : null}
    </M3Screen>
  );
}
