import { requireNativeView } from "expo";
import { StyleSheet } from "react-native";
import { usePalette } from "@/theme/use-palette";

const NativeView = requireNativeView<{
  subtitle?: string;
  subtitleColor?: string;
  indicatorColor?: string;
  refreshEnabled?: boolean;
  refreshing?: boolean;
  onRefresh?: () => void;
  style?: object;
}>("NexiqScrollEdge");

/**
 * Place beside a SwiftUI `Host` whose list scrolls under the navigation bar.
 * It links the list to the bar (large-title collapse, scroll-edge effect), sets
 * the bar's `subtitle` (iOS 26+), and provides pull-to-refresh: pass
 * `onRefresh` and it fires once per pull past the system threshold, and pass
 * `refreshing` to keep its spinner going until the load is done.
 * Draws nothing in the React tree itself.
 */
export function ScrollEdgeLink({
  subtitle,
  refreshing,
  onRefresh,
}: {
  subtitle?: string;
  refreshing?: boolean;
  onRefresh?: () => void;
}) {
  const palette = usePalette();
  return (
    <NativeView
      subtitle={subtitle}
      // Read at render time, so it follows the app's appearance.
      subtitleColor={palette.onSurfaceVariant}
      indicatorColor={palette.primary}
      refreshEnabled={!!onRefresh}
      refreshing={!!onRefresh && !!refreshing}
      onRefresh={onRefresh}
      style={styles.hidden}
    />
  );
}

const styles = StyleSheet.create({
  hidden: { position: "absolute", width: 0, height: 0 },
});
