import { Capsule, Circle, Gauge, HStack, Image, Spacer, Text, VStack, ZStack } from "@expo/ui/swift-ui";
import {
  background,
  containerBackground,
  font,
  foregroundStyle,
  frame,
  gaugeStyle,
  lineLimit,
  minimumScaleFactor,
  padding,
  shapes,
  tint,
  widgetURL,
} from "@expo/ui/swift-ui/modifiers";
import { createWidget, type WidgetEnvironment } from "expo-widgets";

/** One screen as the widget draws it — flattened by the app, as on Android. */
export type FleetWidgetScreen = {
  id: string;
  name: string;
  online: boolean;
  /** Second line, e.g. the playlist name. */
  meta: string;
};

export type FleetWidgetProps = {
  /** When the app last loaded the fleet, in ms since the epoch. */
  updatedAt: number;
  devices: FleetWidgetScreen[];
  /** Nobody is signed in to the app, so there is no fleet to show. */
  signedOut?: boolean;
};

export type FleetWidgetConfiguration = {
  /** Which screens the widget lists; the header always counts the whole fleet. */
  status: "all" | "online" | "offline";
};

/**
 * The fleet on the Home and Lock Screen — the iOS counterpart of the Android
 * widget in `modules/nexiq-widget`, fed the same snapshot by the Fleet screen.
 *
 * Runs in the widget extension's isolated runtime (`'widget'`): only
 * `@expo/ui/swift-ui`, no hooks, no module-level constants — everything it
 * needs is declared inside the function. The function is shipped as source and
 * the runtime provides components and modifiers under their real names, so
 * never alias an import (`background as bg` is undefined there).
 *
 * The rules match the Android widget's: the header counts the whole fleet
 * ("4 of 8 online") while the list follows the widget's status filter, and the
 * footer always says how old the picture is — the widget cannot fetch on its
 * own, so the time is the honest signal.
 */
function FleetWidget(props: FleetWidgetProps, environment: WidgetEnvironment<FleetWidgetConfiguration>) {
  "widget";
  const accent = "#e5561f";
  const online = "#34c759";
  const quiet = "#8e8e93";
  // Props can be missing before the app has registered anything.
  const data = props ?? { updatedAt: 0, devices: [] };
  const devices = data.devices ?? [];
  const total = devices.length;
  const live = devices.filter((device) => device.online).length;
  const status = environment.configuration?.status ?? "all";
  const shown = devices.filter((device) =>
    status === "online" ? device.online : status === "offline" ? !device.online : true,
  );
  const family = environment.widgetFamily;
  const updated = new Date(data.updatedAt || Date.now());
  // Nothing to count: signed out, never loaded, or a fleet with no screens.
  // Each says so with a symbol and a line, instead of "0 of 0 online".
  const blank = data.signedOut
    ? ({ symbol: "person.crop.circle.badge.xmark", title: "Signed Out", body: "Sign in to NEXIQ to see your screens here." } as const)
    : !data.updatedAt
      ? ({ symbol: "arrow.clockwise", title: "Open NEXIQ", body: "Your screens appear here once the app loads your fleet." } as const)
      : devices.length === 0
        ? ({ symbol: "plus", title: "No Screens Yet", body: "Add a screen in NEXIQ with the + button." } as const)
        : null;
  const secondary = foregroundStyle({ type: "hierarchical", style: "secondary" });
  // The app's own card colours, so the widget reads as NEXIQ on the Home Screen.
  const widgetFill = containerBackground(environment.colorScheme === "dark" ? "#1d1b1a" : "#f8f7f5", "widget");

  if (blank && family === "accessoryInline") {
    return <Text modifiers={[widgetURL("nexiq:///")]}>{`NEXIQ · ${blank.title}`}</Text>;
  }

  if (blank && family === "accessoryCircular") {
    return (
      <ZStack modifiers={[widgetURL("nexiq:///")]}>
        <Circle modifiers={[foregroundStyle({ type: "hierarchical", style: "quaternary" })]} />
        <Image systemName={blank.symbol} modifiers={[font({ size: 20, weight: "semibold" })]} />
      </ZStack>
    );
  }

  if (blank && family === "accessoryRectangular") {
    return (
      <VStack
        alignment="leading"
        spacing={1}
        modifiers={[frame({ maxWidth: 100_000, alignment: "leading" }), widgetURL("nexiq:///")]}
      >
        <HStack spacing={4}>
          <Image systemName={blank.symbol} />
          <Text modifiers={[font({ textStyle: "headline" }), lineLimit(1), minimumScaleFactor(0.8)]}>{blank.title}</Text>
        </HStack>
        <Text modifiers={[font({ textStyle: "caption" }), secondary, lineLimit(2), minimumScaleFactor(0.8)]}>{blank.body}</Text>
      </VStack>
    );
  }

  if (family === "accessoryInline") {
    return <Text modifiers={[widgetURL("nexiq:///")]}>{`${live}/${total} screens online`}</Text>;
  }

  if (family === "accessoryCircular") {
    return (
      <Gauge
        value={total ? live / total : 0}
        currentValueLabel={<Text>{String(live)}</Text>}
        modifiers={[gaugeStyle("circular"), widgetURL("nexiq:///")]}
      >
        <Image systemName="tv" />
      </Gauge>
    );
  }

  if (family === "accessoryRectangular") {
    const firstOffline = devices.find((device) => !device.online);
    return (
      <VStack
        alignment="leading"
        spacing={0}
        modifiers={[frame({ maxWidth: 100_000, alignment: "leading" }), widgetURL("nexiq:///")]}
      >
        <HStack spacing={4}>
          <Image systemName="tv.fill" />
          <Text modifiers={[font({ textStyle: "headline" }), lineLimit(1), minimumScaleFactor(0.8)]}>
            {`${live} of ${total} online`}
          </Text>
        </HStack>
        <Text modifiers={[font({ textStyle: "footnote" }), secondary, lineLimit(1), minimumScaleFactor(0.8)]}>
          {firstOffline ? `${firstOffline.name} is offline` : "All screens reporting"}
        </Text>
        <Text date={updated} dateStyle="relative" modifiers={[secondary, font({ textStyle: "caption2" }), lineLimit(1)]} />
      </VStack>
    );
  }

  // ── Home Screen ────────────────────────────────────────
  //
  // Each size gets a fixed row budget so its content always fits: a small
  // widget's content area is ~126pt tall, a medium ~126pt, a large ~322pt, and
  // a two-line row is ~31pt. Overflowing content isn't clipped at the bottom;
  // SwiftUI centres it and pushes the header off the top. Everything is
  // pinned top-leading, single-line, and allowed to shrink a little before it
  // truncates.

  const fill = 100_000;
  const pinned = frame({ maxWidth: fill, maxHeight: fill, alignment: "topLeading" });
  const oneLine = [lineLimit(1), minimumScaleFactor(0.8)];
  // Medium: three tiles. Large: a 2 × 3 grid of cards.
  const rowsFor = family === "systemMedium" ? 3 : 6;
  // A tile is a faint veil over the widget, in either appearance.
  const tileFill = environment.colorScheme === "dark" ? "#ffffff12" : "#0000000a";
  const tileShape = (radius: number) => shapes.roundedRectangle({ cornerRadius: radius, roundedCornerStyle: "continuous" });

  const header = (
    <VStack alignment="leading" spacing={0}>
      <HStack spacing={5}>
        <Image systemName="tv.fill" modifiers={[foregroundStyle(accent), font({ size: 12, weight: "semibold" })]} />
        <Text modifiers={[font({ size: 12, weight: "semibold" }), secondary, ...oneLine]}>Fleet</Text>
      </HStack>
      <HStack spacing={3} alignment="firstTextBaseline">
        <Text modifiers={[font({ size: family === "systemLarge" ? 38 : 34, weight: "light", design: "rounded" }), ...oneLine]}>
          {String(live)}
        </Text>
        <Text modifiers={[font({ textStyle: "footnote", weight: "medium" }), secondary, ...oneLine]}>
          {`of ${total} online`}
        </Text>
      </HStack>
    </VStack>
  );

  const ticks = (
    <HStack spacing={3} modifiers={[frame({ maxWidth: fill, minHeight: 7, maxHeight: 7 })]}>
      {devices.slice(0, 16).map((device) => (
        <Capsule
          key={device.id}
          modifiers={[
            foregroundStyle(device.online ? accent : { type: "hierarchical", style: "quaternary" }),
            frame({ maxWidth: fill, minHeight: 7, maxHeight: 7 }),
          ]}
        />
      ))}
    </HStack>
  );

  const footer = (
    <HStack spacing={3}>
      <Text modifiers={[font({ textStyle: "caption2" }), secondary, ...oneLine]}>Updated</Text>
      <Text date={updated} dateStyle="relative" modifiers={[font({ textStyle: "caption2" }), secondary, ...oneLine]} />
    </HStack>
  );

  // The screen's icon: a filled circle, the accent when live — the same mark
  // the Fleet screen's cards use.
  const bubble = (device: FleetWidgetScreen, size: number) => (
    <ZStack modifiers={[frame({ width: size, height: size })]}>
      <Circle modifiers={[foregroundStyle(device.online ? accent : { type: "hierarchical", style: "quaternary" })]} />
      <Image
        systemName={device.online ? "tv.fill" : "tv"}
        modifiers={[font({ size: size * 0.46, weight: "semibold" }), foregroundStyle(device.online ? "#ffffff" : quiet)]}
      />
    </ZStack>
  );

  // Medium: a compact tile per screen.
  const tile = (device: FleetWidgetScreen) => (
    <HStack
      key={device.id}
      spacing={8}
      modifiers={[
        padding({ horizontal: 8, vertical: 5 }),
        frame({ maxWidth: fill, alignment: "leading" }),
        background(tileFill, tileShape(11)),
      ]}
    >
      {bubble(device, 22)}
      <VStack alignment="leading" spacing={0}>
        <Text modifiers={[font({ textStyle: "caption", weight: "semibold" }), ...oneLine]}>{device.name}</Text>
        <Text modifiers={[font({ size: 10 }), secondary, ...oneLine]}>{device.online ? device.meta : "Offline"}</Text>
      </VStack>
      <Spacer />
    </HStack>
  );

  // Large: a card per screen, two to a row — icon beside the name, so three
  // rows fit under the header (~46pt each against a ~322pt content area).
  const card = (device: FleetWidgetScreen) => (
    <HStack
      key={device.id}
      spacing={8}
      modifiers={[
        padding({ all: 10 }),
        frame({ maxWidth: fill, alignment: "leading" }),
        background(tileFill, tileShape(16)),
      ]}
    >
      {bubble(device, 26)}
      <VStack alignment="leading" spacing={0}>
        <Text modifiers={[font({ textStyle: "footnote", weight: "semibold" }), ...oneLine]}>{device.name}</Text>
        <Text modifiers={[font({ textStyle: "caption2" }), secondary, ...oneLine]}>{device.online ? device.meta : "Offline"}</Text>
      </VStack>
      <Spacer />
    </HStack>
  );

  // Offline screens first: they are the ones that need someone.
  const ordered = [...shown].sort((a, b) => Number(a.online) - Number(b.online));
  const listed = ordered.slice(0, rowsFor);
  const rest = shown.length - listed.length;
  const more = rest > 0 ? (
    <Text modifiers={[font({ textStyle: "caption2", weight: "medium" }), secondary, ...oneLine]}>{`+${rest} more`}</Text>
  ) : null;

  const empty = (
    <Text modifiers={[font({ textStyle: "caption" }), secondary, lineLimit(2)]}>
      {total === 0 ? "Open NEXIQ to load your fleet." : `No ${status} screens`}
    </Text>
  );

  // The overview every size starts with: count, gauge, freshness.
  const overview = (
    <VStack alignment="leading" spacing={0} modifiers={[pinned]}>
      {header}
      <Spacer />
      {total > 0 ? ticks : empty}
      <VStack modifiers={[frame({ height: 8 })]}>
        <Spacer />
      </VStack>
      {footer}
    </VStack>
  );

  // Every Home Screen size: the NEXIQ label, then the state centred in what's
  // left: a symbol in a quiet circle, a title, one line of what to do.
  if (blank) {
    const large = family === "systemLarge";
    return (
      <VStack
        alignment="leading"
        spacing={0}
        modifiers={[pinned, widgetFill, widgetURL("nexiq:///"), tint(accent)]}
      >
        <HStack spacing={5}>
          <Image systemName="tv.fill" modifiers={[foregroundStyle(accent), font({ size: 12, weight: "semibold" })]} />
          <Text modifiers={[font({ size: 12, weight: "semibold" }), secondary, ...oneLine]}>NEXIQ</Text>
        </HStack>
        <Spacer />
        <HStack spacing={12} modifiers={[frame({ maxWidth: fill, alignment: "leading" })]}>
          <ZStack modifiers={[frame({ width: large ? 52 : 40, height: large ? 52 : 40 })]}>
            <Circle modifiers={[foregroundStyle(accent)]} />
            <Image
              systemName={blank.symbol}
              modifiers={[font({ size: large ? 24 : 18, weight: "semibold" }), foregroundStyle("#ffffff")]}
            />
          </ZStack>
          {family === "systemSmall" ? null : (
            <VStack alignment="leading" spacing={2}>
              <Text modifiers={[font({ textStyle: large ? "title3" : "headline" }), ...oneLine]}>{blank.title}</Text>
              <Text modifiers={[font({ textStyle: "footnote" }), secondary, lineLimit(2)]}>{blank.body}</Text>
            </VStack>
          )}
        </HStack>
        {family === "systemSmall" ? (
          <VStack alignment="leading" spacing={2} modifiers={[padding({ top: 10 })]}>
            <Text modifiers={[font({ textStyle: "headline" }), ...oneLine]}>{blank.title}</Text>
            <Text modifiers={[font({ textStyle: "caption" }), secondary, lineLimit(3)]}>{blank.body}</Text>
          </VStack>
        ) : null}
        <Spacer />
      </VStack>
    );
  }

  if (family === "systemSmall") {
    return (
      <VStack modifiers={[pinned, widgetFill, widgetURL("nexiq:///"), tint(accent)]}>{overview}</VStack>
    );
  }

  if (family === "systemMedium") {
    return (
      <HStack spacing={16} alignment="top" modifiers={[pinned, widgetFill, widgetURL("nexiq:///"), tint(accent)]}>
        {overview}
        <VStack alignment="leading" spacing={5} modifiers={[pinned]}>
          {listed.length ? listed.map(tile) : empty}
          {more}
        </VStack>
      </HStack>
    );
  }

  // systemLarge: the overview across the top, then the screens as cards.
  const pairs: FleetWidgetScreen[][] = [];
  for (let i = 0; i < listed.length; i += 2) pairs.push(listed.slice(i, i + 2));
  return (
    <VStack alignment="leading" spacing={10} modifiers={[pinned, widgetFill, widgetURL("nexiq:///"), tint(accent)]}>
      {header}
      {total > 0 ? ticks : null}
      <VStack alignment="leading" spacing={8} modifiers={[padding({ top: 2 })]}>
        {listed.length
          ? pairs.map((pair) => (
              <HStack key={pair.map((device) => device.id).join("+")} spacing={8} modifiers={[frame({ maxWidth: fill })]}>
                {pair.map(card)}
                {/* Holds the half width without adding height to the row. */}
                {pair.length === 1 ? (
                  <VStack modifiers={[frame({ maxWidth: fill, minHeight: 0, maxHeight: 0 })]}>
                    <Spacer />
                  </VStack>
                ) : null}
              </HStack>
            ))
          : empty}
      </VStack>
      <Spacer />
      <HStack>
        {footer}
        <Spacer />
        {more}
      </HStack>
    </VStack>
  );
}

export default createWidget<FleetWidgetProps, FleetWidgetConfiguration>("FleetWidget", FleetWidget, {
  updatedAt: 0,
  devices: [],
  signedOut: false,
});
