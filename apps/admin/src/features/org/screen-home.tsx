import { ArrowDown, ArrowUp } from "lucide-react";
import { useState } from "react";
import { ApiError, client, unwrap } from "@/api/client";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { byId, ok, useWrite, type Device } from "./queries";

const labels: Record<string, string> = {
  playback: "Playback",
  network: "Network",
  cloud: "Cloud",
  output: "Output",
  storage: "Storage",
  settings: "Settings",
};

type Preferences = NonNullable<Device["home_preferences"]>;

export function ScreenHome({ device, reload }: { device: Device; reload: () => void }) {
  const [draft, setDraft] = useState<Preferences>(
    device.home_preferences ?? {
      show_home: true,
      show_top_shelf: true,
      tiles: Object.keys(labels),
    },
  );
  const save = useWrite(
    (value: Preferences | null) =>
      unwrap(
        client.PATCH("/v1/devices/{id}", {
          params: {
            ...byId(device.id).params,
            header: { "If-Match": `"${device.home_preferences_version ?? 0}"` },
          },
          body: { home_preferences: value },
        }),
      ),
    [ok.device(device.id), ok.devicesAll],
    "Home preferences saved",
  );
  const apply = (value: Preferences | null) =>
    save.mutate(value, {
      onError: (error) => {
        if (error instanceof ApiError && error.status === 412) reload();
      },
    });
  const move = (index: number, step: number) => {
    const tiles = [...draft.tiles];
    [tiles[index], tiles[index + step]] = [tiles[index + step], tiles[index]];
    setDraft({ ...draft, tiles });
  };

  return (
    <Card>
      <CardHeader>
        <CardTitle>Home preferences</CardTitle>
        <CardDescription>
          {device.home_preferences ? "Managed by this organization." : "Managed on the display."}{" "}
          Saved changes reach the display when it syncs.
        </CardDescription>
      </CardHeader>
      <CardContent className="grid gap-4">
        <div className="flex items-center gap-2">
          <Checkbox
            id="screen-home-enabled"
            checked={draft.show_home}
            onCheckedChange={(on) => setDraft({ ...draft, show_home: on === true })}
          />
          <Label htmlFor="screen-home-enabled">Open Home with the remote</Label>
        </div>
        <div className="flex items-center gap-2">
          <Checkbox
            id="screen-home-playback"
            checked={draft.show_top_shelf}
            onCheckedChange={(on) => setDraft({ ...draft, show_top_shelf: on === true })}
          />
          <Label htmlFor="screen-home-playback">Show the playback row</Label>
        </div>
        <ol aria-label="Home tile order" className="grid gap-1">
          {[
            ...draft.tiles,
            ...Object.keys(labels).filter((tile) => !draft.tiles.includes(tile)),
          ].map((tile, index) => (
            <li key={tile} className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Checkbox
                  id={`screen-home-tile-${tile}`}
                  checked={index < draft.tiles.length}
                  disabled={tile === "settings"}
                  onCheckedChange={(on) =>
                    setDraft({
                      ...draft,
                      tiles:
                        on === true
                          ? [...draft.tiles, tile]
                          : draft.tiles.filter((item) => item !== tile),
                    })
                  }
                />
                <Label htmlFor={`screen-home-tile-${tile}`}>{labels[tile]}</Label>
              </div>
              {index < draft.tiles.length && (
                <div className="flex">
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label={`Move ${labels[tile]} up`}
                    disabled={index === 0}
                    onClick={() => move(index, -1)}
                  >
                    <ArrowUp />
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label={`Move ${labels[tile]} down`}
                    disabled={index === draft.tiles.length - 1}
                    onClick={() => move(index, 1)}
                  >
                    <ArrowDown />
                  </Button>
                </div>
              )}
            </li>
          ))}
        </ol>
        <div className="flex flex-wrap gap-2">
          <Button disabled={save.isPending} onClick={() => apply(draft)}>
            Save Home preferences
          </Button>
          {device.home_preferences && (
            <Button variant="outline" disabled={save.isPending} onClick={() => apply(null)}>
              Manage on the display
            </Button>
          )}
        </div>
      </CardContent>
    </Card>
  );
}
