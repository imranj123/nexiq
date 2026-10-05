import { useEffect } from "react";
import { StyleSheet, View, useWindowDimensions, type DimensionValue } from "react-native";
import Animated, {
  Easing,
  cancelAnimation,
  useAnimatedStyle,
  useReducedMotion,
  useSharedValue,
  withRepeat,
  withTiming,
  type SharedValue,
} from "react-native-reanimated";

import { palette } from "@/theme/material";
import type { M3SkeletonProps } from "@/components/m3/types";

// The shape of what's coming, while a screen loads for the first time: grey
// blocks where the cards or rows will be, breathing together, instead of a
// spinner and then the page popping in. One shared value drives every block
// on the UI thread (Reanimated), and it holds still when the phone asks for
// less motion. The kit hosts it in each platform's tree (M3Skeleton).

/** The screen's content width: the kit's lists pad 16 on each side. */
const GUTTER = 32;

export function SkeletonBlocks({ variant = "rows", count }: M3SkeletonProps) {
  const { width: window } = useWindowDimensions();
  const width = window - GUTTER;
  const still = useReducedMotion();
  const pulse = useSharedValue(1);
  useEffect(() => {
    if (still) return;
    pulse.value = withRepeat(withTiming(0.45, { duration: 850, easing: Easing.inOut(Easing.sin) }), -1, true);
    return () => cancelAnimation(pulse);
  }, [still, pulse]);

  return (
    <View style={{ width, gap: 12, paddingVertical: 8 }} accessibilityLabel="Loading" accessibilityRole="progressbar">
      {variant === "cards" ? (
        <>
          <Block pulse={pulse} height={170} radius={32} />
          {Array.from({ length: count ?? 2 }, (_, row) => (
            <View key={row} style={styles.pair}>
              <Card pulse={pulse} />
              <Card pulse={pulse} />
            </View>
          ))}
        </>
      ) : variant === "detail" ? (
        <>
          <Block pulse={pulse} height={170} radius={32} />
          <Line pulse={pulse} width="40%" height={20} />
          {Array.from({ length: count ?? 4 }, (_, row) => (
            <Row key={row} pulse={pulse} />
          ))}
        </>
      ) : (
        Array.from({ length: count ?? 7 }, (_, row) => <Row key={row} pulse={pulse} />)
      )}
    </View>
  );
}

function Block({ pulse, height, radius, width = "100%" }: { pulse: SharedValue<number>; height: number; radius: number; width?: DimensionValue }) {
  const style = useAnimatedStyle(() => ({ opacity: pulse.value }));
  return <Animated.View style={[{ width, height, borderRadius: radius, backgroundColor: palette.surfaceContainerHigh }, style]} />;
}

function Line({ pulse, width, height = 14 }: { pulse: SharedValue<number>; width: DimensionValue; height?: number }) {
  return <Block pulse={pulse} height={height} radius={height / 2} width={width} />;
}

/** A list row: a leading tile, a title and a line under it. */
function Row({ pulse }: { pulse: SharedValue<number> }) {
  return (
    <View style={[styles.row, { backgroundColor: palette.surfaceContainerLow }]}>
      <Block pulse={pulse} height={40} radius={12} width={40} />
      <View style={styles.lines}>
        <Line pulse={pulse} width="62%" />
        <Line pulse={pulse} width="38%" height={11} />
      </View>
    </View>
  );
}

/** A half card: an icon blob, a title and a caption. */
function Card({ pulse }: { pulse: SharedValue<number> }) {
  return (
    <View style={[styles.card, { backgroundColor: palette.surfaceContainerLow }]}>
      <Block pulse={pulse} height={44} radius={22} width={44} />
      <View style={styles.cardLines}>
        <Line pulse={pulse} width="70%" height={16} />
        <Line pulse={pulse} width="45%" height={11} />
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  pair: { flexDirection: "row", gap: 12 },
  row: { flexDirection: "row", alignItems: "center", gap: 14, padding: 14, borderRadius: 20 },
  card: { flex: 1, height: 150, padding: 18, borderRadius: 32, justifyContent: "space-between" },
  lines: { flex: 1, gap: 8 },
  cardLines: { gap: 8 },
});
