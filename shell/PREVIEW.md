# Previewing NEXIQ OS screens

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

For agents and people who want to see a screen without a TV. The contract (scene in, PNG and layer
tree out) is `protocol/shell-preview/`.

## Build once

- Mac: `cmake --workflow dev` in `shell/`, then use `build/dev/nexiq-preview`.
- Linux or CI: in the build image (`shell/AGENTS.md`), `build/test-arm/nexiq-preview`.

## Look at a screen

```sh
nexiq-preview list                                   # every screen and its sample states
nexiq-preview render --screen sample --fixture second --png out.png --tree out.json
nexiq-preview render --screen sample --state '{"title":"Hi","choices":["A","B"]}' --focus A
nexiq-preview render scene.json                      # a scene file (schemas/scene.schema.json)
```

Options: `--size WxH` (default 1280x720; design pixels are always 720 high), `--time ms` (how long
after the screen appeared), `--board pi3|pi4|pi5|cm5|zero2w`, `--reduced-motion`. Without `--tree`
the layer tree goes to standard output.

The same scene gives the same bytes, so a changed PNG means a changed screen.

## Change a screen and check it

1. Screens live in `shell/src/screens/`. Each is a state struct, its `from_json`, a view function and a
   `screen<State>(id, view, fixtures)` registration, listed in `screens/all.cpp`.
2. Edit the view or add a fixture for the case you are working on.
3. Rebuild (`cmake --build build/dev`), render, and read both outputs: the PNG for the look, the tree
   for facts (each layer's `id`, `bounds` in design pixels, `text`, `fill`, `focused`, `animating`).
4. `cmake --workflow dev` runs the tests, which lay out every fixture of every screen.

## Drive a screen: sessions over HTTP

`nexiq-preview serve` keeps screens on between calls, so keys move focus and time moves animations.
It listens on `127.0.0.1:8091`; on any other address it needs a token (made up and printed when none
is given), sent as `Authorization: Bearer <token>`. JSON in and out, pictures as `image/png`:

| Call | What |
|---|---|
| `GET /screens` | Every screen and its fixtures |
| `POST /render` (a scene) | A PNG of it; `?tree=1` for its layer tree |
| `POST /sessions` (a scene) | Keeps that screen on; answers `{"id", "screen", "focused"}` |
| `POST /sessions` `{"app": {"fixture": "state-unclaimed"}}` | The whole TV: OS 1's app on a fake nexiqd, from a `protocol/player-fixtures` state (or `{"state": {...}}`) |
| `POST /sessions/{id}/keys` `{"keys": ["down", "select"], "settle_ms": 600}` | Presses keys (`up down left right select back home menu`), then lets it settle |
| `POST /sessions/{id}/time` `{"ms": 500}` | Lets time pass |
| `GET /sessions/{id}/screenshot`, `/tree`, `/daemon` | What it shows, its layer tree (the scene in it renders that page on its own), and what the fake nexiqd holds (what Setup saved) |
| `DELETE /sessions/{id}` | Ends it (eight at most at once) |

Walking the Setup Assistant with nothing but `curl` (Bluetooth off, so it starts at the chooser):

```sh
nexiq-preview serve &
P=http://127.0.0.1:8091
python3 -c "import json; s=json.load(open('protocol/player-fixtures/state-unclaimed.json')); \
  s.pop('ble'); s['network_ssid']='Harbour'; print(json.dumps({'app': {'state': s}}))" > open.json
curl -s -X POST --data-binary @open.json $P/sessions          # {"id":"s1","screen":"setup.chooser",…}
curl -s $P/sessions/s1/screenshot -o 1.png
curl -s -X POST -d '{"keys":["down","select"]}' $P/sessions/s1/keys   # setup.region
curl -s $P/sessions/s1/screenshot -o 2.png                    # …and so on, a picture a step
curl -s $P/sessions/s1/daemon                                 # setup_complete, region, language, name
```

## MCP

`nexiq-preview mcp` offers the same calls as MCP tools on standard input and output: `list_screens`,
`render_screen`, `open_session`, `press_keys`, `advance_time`, `screenshot` (an image), `layer_tree`,
`daemon_state` and `close_session`. In Claude Code:

```sh
claude mcp add nexiq-preview -- /path/to/shell/build/dev/nexiq-preview mcp
```

Any MCP client (ChatGPT, others) runs the same command. With `--remote http://<host>:8091 --token T` the
tools drive a server instead: `nexiq-preview serve` elsewhere, or a development screen.

## A development screen

A development image starts the shell with `--preview-port 8091`, and its journal and Settings › About
show the token (`preview: port 8091, token …`). The screen speaks the same API with one session,
`panel`, that is the screen itself: `/sessions/panel/keys`, `/sessions/panel/screenshot` (the frame on
the panel) and `/sessions/panel/tree` (whose `state` is the app's mode, screen and focus, in place of a
scene). Keys reach the screen on its next frame. So the same tools drive it:

```sh
nexiq-preview mcp --remote http://<screen-ip>:8091 --token <token>
```

A release image has neither `nexiq-preview` nor the drop-in that starts the shell with it
(`os/buildroot/board/nexiq/common/post-build.sh`, tested by `os/tests/pkg-shell.sh`).


## Ember palette

Edit [assets/theme.json](assets/theme.json) to change the packaged OS palette.
Reconfigure and rebuild the shell, then regenerate the firmware splash with
the command in the boot continuity test. Use the same palette for both build
steps so the handoff keeps the same colors.

For a preview or a development service, set `NEXIQ_THEME` to an absolute path
to a JSON file and restart the process. A partial file overrides the named
tokens. Invalid values leave the full packaged palette in use. This
environment setting applies after firmware has handed off the display.


## Approved OS 1 screens

The Ember review pack in `assets/review/screens.json` maps all 67 entries in
the approved review to the device's native screen components. The developer
build with Rhea enabled includes them under `review.<ID>`.

```sh
nexiq-preview render --screen review.S12 --board pi3 --time 1000 --png setup-network.png
exec nexiq-dev screen review.M02
```

Reference signage and the developer login capture are fixture artwork.
Review screens use sample state and never run privileged actions. The
dual-output and rollback test, signed OS 0 migration, and the recovery flows
use fixtures pending their platform integration.
