import { useEffect, useMemo, useRef, useState } from "react";
import { StyleSheet, View } from "react-native";
import Animated, {
  Easing,
  FadeIn,
  cancelAnimation,
  useAnimatedStyle,
  useReducedMotion,
  useSharedValue,
  withDelay,
  withRepeat,
  withSequence,
  withTiming,
} from "react-native-reanimated";

import { palette } from "@/theme/material";

// The fleet's headline card as a starlit ceiling: a field of small stars,
// each twinkling at its own pace. The field grows with the fleet, the share
// that shine bright follows how much of it is online, a screen coming online
// flares as a new star, and while any screen is up a shooting star crosses
// now and then. It all runs on the UI thread (Reanimated), and holds still
// when the phone asks for less motion.

const BASE_STARS = 24;
const STARS_PER_SCREEN = 12;
const MAX_STARS = 140;

interface Star {
  x: number;
  y: number;
  size: number;
  period: number;
  delay: number;
}

/** The same field every time for the same count: stars don't jump about. */
function field(count: number): Star[] {
  let seed = 0x9e3779b9;
  const next = () => {
    seed = (seed + 0x6d2b79f5) | 0;
    let t = Math.imul(seed ^ (seed >>> 15), 1 | seed);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
  return Array.from({ length: count }, () => ({
    x: next() * 100,
    y: next() * 100,
    size: 1.2 + next() * 1.6,
    period: 1600 + next() * 2600,
    delay: next() * 3000,
  }));
}

/** How many stars a fleet of `total` screens gets. */
export function starCount(total: number): number {
  return Math.min(MAX_STARS, BASE_STARS + total * STARS_PER_SCREEN);
}

export function StarField({ total, online }: { total: number; online: number }) {
  const still = useReducedMotion();
  const color = palette.primary;
  const count = starCount(total);
  const stars = useMemo(() => field(MAX_STARS), []);
  // A quarter shine even with nothing online; the rest light with the fleet.
  const lit = Math.round(count * (0.25 + 0.75 * (total ? online / total : 0)));

  // A screen coming online flares where its star sits.
  const [flares, setFlares] = useState<{ id: number; star: Star }[]>([]);
  const before = useRef(online);
  const nextFlare = useRef(0);
  const timers = useRef(new Set<ReturnType<typeof setTimeout>>());
  useEffect(() => {
    const rose = online - before.current;
    before.current = online;
    if (rose <= 0 || still) return;
    const born = Array.from({ length: Math.min(rose, 4) }, () => ({
      id: nextFlare.current++,
      star: stars[Math.floor(Math.random() * count)],
    }));
    setFlares((prev) => [...prev, ...born]);
    // Each flare clears itself, even if another screen comes online meanwhile.
    const timer = setTimeout(() => {
      timers.current.delete(timer);
      setFlares((prev) => prev.filter((f) => !born.includes(f)));
    }, 1600);
    timers.current.add(timer);
  }, [online, count, stars, still]);
  useEffect(() => {
    const pending = timers.current;
    return () => pending.forEach(clearTimeout);
  }, []);

  return (
    <View style={StyleSheet.absoluteFill} pointerEvents="none">
      {stars.slice(0, count).map((star, index) => (
        <Twinkle key={index} star={star} bright={index < lit} color={color} still={still} />
      ))}
      {flares.map((flare) => (
        <Flare key={flare.id} star={flare.star} color={color} />
      ))}
      {online > 0 && !still ? <ShootingStar color={color} /> : null}
    </View>
  );
}

function Twinkle({ star, bright, color, still }: { star: Star; bright: boolean; color: string; still: boolean }) {
  const glow = useSharedValue(bright ? 0.7 : 0.18);
  useEffect(() => {
    const high = bright ? 1 : 0.35;
    const low = bright ? 0.35 : 0.08;
    if (still) {
      glow.value = withTiming(bright ? 0.8 : 0.2, { duration: 300 });
      return;
    }
    const half = { duration: star.period / 2, easing: Easing.inOut(Easing.sin) };
    glow.value = withDelay(star.delay, withRepeat(withSequence(withTiming(high, half), withTiming(low, half)), -1, false));
    return () => cancelAnimation(glow);
  }, [bright, still, star, glow]);
  const style = useAnimatedStyle(() => ({ opacity: glow.value }));
  const size = bright ? star.size + 0.6 : star.size;
  return (
    <Animated.View
      entering={FadeIn.duration(900)}
      style={[
        styles.star,
        { left: `${star.x}%`, top: `${star.y}%`, width: size, height: size, borderRadius: size / 2, backgroundColor: color },
        style,
      ]}
    />
  );
}

/** A star flaring as a screen comes online: it swells, then settles. */
function Flare({ star, color }: { star: Star; color: string }) {
  const t = useSharedValue(0);
  useEffect(() => {
    t.value = withTiming(1, { duration: 1400, easing: Easing.out(Easing.cubic) });
  }, [t]);
  const style = useAnimatedStyle(() => ({
    opacity: t.value < 0.25 ? t.value * 4 : 1 - (t.value - 0.25) / 0.75,
    transform: [{ scale: 0.4 + t.value * 3.2 }],
  }));
  return (
    <Animated.View
      style={[styles.flare, { left: `${star.x}%`, top: `${star.y}%`, backgroundColor: color, shadowColor: color }, style]}
    />
  );
}

/** Now and then, a thin streak across the top of the card. */
function ShootingStar({ color }: { color: string }) {
  const t = useSharedValue(0);
  useEffect(() => {
    t.value = withRepeat(
      withSequence(
        withDelay(7000 + Math.random() * 6000, withTiming(1, { duration: 900, easing: Easing.out(Easing.quad) })),
        withTiming(0, { duration: 0 }),
      ),
      -1,
      false,
    );
    return () => cancelAnimation(t);
  }, [t]);
  const style = useAnimatedStyle(() => ({
    opacity: t.value === 0 ? 0 : Math.sin(t.value * Math.PI),
    transform: [{ translateX: -40 + t.value * 260 }, { translateY: t.value * 70 }, { rotate: "15deg" }],
  }));
  return <Animated.View style={[styles.streak, { backgroundColor: color }, style]} />;
}

const styles = StyleSheet.create({
  star: { position: "absolute" },
  flare: {
    position: "absolute",
    width: 6,
    height: 6,
    borderRadius: 3,
    shadowOpacity: 0.9,
    shadowRadius: 6,
    shadowOffset: { width: 0, height: 0 },
  },
  streak: { position: "absolute", left: "20%", top: "8%", width: 46, height: 1.5, borderRadius: 1 },
});
