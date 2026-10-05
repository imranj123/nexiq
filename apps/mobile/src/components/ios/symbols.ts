import { Image } from "react-native";
import type { SFSymbol } from "sf-symbols-typescript";

/**
 * Screens pass icons as `require()`d Android vector drawables, because that is
 * what the Compose kit draws. SwiftUI cannot render those, so iOS looks the
 * drawable up by file name and draws the SF Symbol that means the same thing.
 *
 * Adding an icon with `scripts/add-icon.mjs` means adding its symbol here too;
 * an unmapped drawable draws nothing rather than a wrong glyph.
 */
const SYMBOLS: Record<string, SFSymbol> = {
  account_circle: "person.crop.circle",
  add: "plus",
  add_circle: "plus.circle",
  add_circle_fill: "plus.circle.fill",
  apartment: "building.2",
  arrow_back: "chevron.left",
  arrow_downward: "arrow.down",
  arrow_outward: "arrow.up.right",
  arrow_upward: "arrow.up",
  bar_chart: "chart.bar",
  // SF Symbols has no Bluetooth mark; iOS itself draws radio waves.
  bluetooth: "dot.radiowaves.left.and.right",
  bluetooth_searching: "iphone.radiowaves.left.and.right",
  bolt: "bolt.fill",
  brightness_auto: "circle.lefthalf.filled",
  cancel: "xmark.circle",
  cast: "airplayvideo",
  check: "checkmark",
  check_circle: "checkmark.circle",
  credit_card: "creditcard",
  group: "person.2",
  open_in_new: "arrow.up.right.square",
  receipt_long: "doc.text",
  workspace_premium: "rosette",
  chevron_right: "chevron.right",
  close: "xmark",
  cloud: "cloud",
  contrast: "circle.lefthalf.filled",
  create_new_folder: "folder.badge.plus",
  dark_mode: "moon",
  dashboard: "rectangle.split.2x1",
  delete: "trash",
  drive_file_move: "folder",
  edit: "pencil",
  encrypted: "lock.shield",
  error: "exclamationmark.circle",
  expand_more: "chevron.down",
  folder: "folder",
  history: "clock.arrow.circlepath",
  image: "photo",
  inbox: "tray",
  info: "info.circle",
  install_mobile: "iphone.and.arrow.forward",
  lan: "network",
  light_mode: "sun.max",
  location_on: "mappin.circle",
  lock: "lock",
  logout: "rectangle.portrait.and.arrow.right",
  monitor: "tv",
  monitor_fill: "tv.fill",
  more_horiz: "ellipsis",
  more_horiz_fill: "ellipsis",
  movie: "film",
  network_wifi_1_bar: "wifi",
  network_wifi_2_bar: "wifi",
  network_wifi_3_bar: "wifi",
  no_accounts: "person.crop.circle.badge.xmark",
  pending: "clock",
  photo_camera: "camera",
  photo_library: "photo.on.rectangle",
  pin: "number",
  playlist_add: "text.badge.plus",
  playlist_play: "list.and.film",
  radio_button_unchecked: "circle",
  refresh: "arrow.clockwise",
  restart_alt: "power",
  save: "square.and.arrow.down",
  schedule: "clock",
  sd_card: "sdcard",
  search: "magnifyingglass",
  send: "paperplane",
  sensors: "dot.radiowaves.left.and.right",
  signal_wifi_0_bar: "wifi.exclamationmark",
  signal_wifi_4_bar: "wifi",
  storage: "externaldrive",
  system_update: "arrow.down.circle",
  text_fields: "textformat",
  timer: "timer",
  tv_signin: "tv.badge.wifi",
  upload: "square.and.arrow.up",
  verified: "checkmark.seal",
  warning: "exclamationmark.triangle.fill",
  waving_hand: "hand.wave",
  widgets: "square.grid.2x2",
  wifi: "wifi",
  wifi_off: "wifi.slash",
};

const cache = new Map<number, SFSymbol | undefined>();

/** The SF Symbol for a `require()`d drawable, if one is mapped. */
export function symbolFor(drawable?: number): SFSymbol | undefined {
  if (drawable == null) return undefined;
  if (cache.has(drawable)) return cache.get(drawable);
  // The name can sit in the path (a release build's bundled file) or in the
  // query (Expo's dev server: `…/assets/?unstable_path=./assets/icons/monitor.xml`),
  // so match it wherever it appears rather than taking the last path segment.
  const uri = decodeURIComponent(Image.resolveAssetSource(drawable)?.uri ?? "");
  const name = /([A-Za-z0-9_]+)\.xml\b/.exec(uri)?.[1] ?? "";
  const symbol = SYMBOLS[name];
  cache.set(drawable, symbol);
  return symbol;
}
