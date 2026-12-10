# Hosted Rhea controls

The Ember Settings overview, Settings lists, Service sheet and control strip
use the hosted Rhea runtime in developer images. The shell keeps the existing
screen IDs, controllers, TV input, compositor and presentation. ADR 0029
records the integration boundary. Device builds continue to gate Rhea on the
Pi 3 checkpoint.

## Run and preview

```sh
cmake -S shell -B shell/build/rhea -G Ninja -DCMAKE_BUILD_TYPE=Debug -DNEXIQ_RHEA_SETTINGS=ON
cmake --build shell/build/rhea --parallel 4
ctest --test-dir shell/build/rhea --output-on-failure
shell/build/rhea/nexiq-preview render --screen settings.page --focus Network --png /tmp/settings.png --tree /tmp/settings.json
shell/build/rhea/nexiq-shell --fake-daemon protocol/player-fixtures/state-full.json
```

In the window, H opens Service, arrows move focus, Return selects and Escape
goes back. Choose Settings for the six-tile overview. Use
`--screen settings.page --fixture default` to open it directly.
The default `cmake --workflow dev` uses the shell widget fallback for the
same Settings and Service layouts.

Linux sanitizer and GPU checks (native host architecture):

```sh
docker build -t nexiq-shell-build shell/docker
docker run --rm -v "$PWD":/repo -w /repo/shell nexiq-shell-build sh -c \
  'cmake --preset test -B build/rhea-linux -DNEXIQ_RHEA_SETTINGS=ON && cmake --build build/rhea-linux --parallel 4 && ctest --test-dir build/rhea-linux --output-on-failure'
```

## Device checkpoint

For a development Buildroot image:

```sh
NEXIQ_PLATFORM=linux/amd64 NEXIQ_RHEA_PROOF=1 NEXIQ_FLAVOR=development \
  NEXIQ_OS_VERSION=1.0.0-dev.20261107 bash os/docker/build.sh rpi3_64_os1
```

Use `NEXIQ_PLATFORM=linux/amd64` on Apple Silicon. The build helper updates
reused configurations and rebuilds the shell when the proof option changes.
Release image assembly checks the installed shell configuration and refuses a
proof binary, including one left in a reused target directory.

Record image hash, board, power supply, display mode, ten-minute frame statistics,
video pipeline and memory usage. Walk Settings over video using the remote and
phone; test focus, reduced motion and representative existing-language strings.
Required: Pi 3 UI 60 fps with no media interruption, working text/input, and the
existing 720p video cap. Hardware results are not established by desktop previews.

## Integration and limits

Rhea owns box layout and produces draw lists in null native windows. NEXIQ owns
DRM/KMS, presentation, backdrop composition, geometric remote focus and motion.
Rhea renders on that same thread without workers or its own presentation loop.
Text widgets use hosted viewport callbacks into the existing FreeType/HarfBuzz
font service. Semantic layers expose the Rhea row geometry and text to previews
and the shell focus engine; they do not draw duplicate glyphs.

The prototype renderer supports the page's rounded uniform-corner rectangles,
borders, textures, glyph atlases, clipping and viewport callbacks. Other primitives
and tinted images fail explicitly. This is not a complete general Rhea backend.
The page preserves the existing font coverage; new translations or additional
font coverage are not claimed. Validate all supported-language strings at the
checkpoint before migrating their pages.

The immutable runtime subset, licences and upstream review are recorded in
`third_party/rhea/NEXIQ.md`. No X11, Vulkan, web component, examples, designer or
host XML compiler is built or shipped. Renderer GL resources live with their layer
and must be destroyed with the owning GL context current, as other shell caches do.
