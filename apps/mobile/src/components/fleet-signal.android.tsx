import { useState } from "react";
import { Box } from "@expo/ui/jetpack-compose";
import {
  animated,
  background,
  clip,
  graphicsLayer,
  height,
  matchParentSize,
  onSizeChanged,
  Shapes,
  size,
  tween,
  width,
} from "@expo/ui/jetpack-compose/modifiers";
import { usePalette } from "@/theme/use-palette";
import { LINKS, particleTargets, starSize, starAlpha } from "./fleet-particles";
import { useFleetSignal } from "./use-fleet-signal";

/** Full-card mesh; each particle drifts and its links follow on the native renderer. */
export function FleetSignal({
  onlineIds,
  loading,
}: {
  onlineIds: string[];
  loading: boolean;
}) {
  const palette = usePalette();
  const { phase, connected, reduced } = useFleetSignal(onlineIds, loading);
  const [bounds, setBounds] = useState({ width: 0, height: 0 });
  const duration = reduced ? 0 : connected ? 300 : 6400;
  const motion = tween({ durationMillis: reduced ? 0 : 6400, easing: "ease" });
  const ready = bounds.width > 0 && bounds.height > 0;
  const points = particleTargets(bounds.width, bounds.height, phase, reduced);
  const resting = particleTargets(bounds.width, bounds.height, false, true);
  return (
    <Box
      modifiers={[
        matchParentSize(),
        onSizeChanged((next) =>
          setBounds((current) =>
            current.width === next.width && current.height === next.height
              ? current
              : next,
          ),
        ),
      ]}
    >
      <Box modifiers={[matchParentSize()]}>
        {ready &&
          LINKS.map(([from, to], index) => {
            const a = points[from],
              b = points[to];
            const length = Math.hypot(b.x - a.x, b.y - a.y);
            const baseLength = Math.max(
              1,
              Math.hypot(
                resting[to].x - resting[from].x,
                resting[to].y - resting[from].y,
              ),
            );
            const angle = (Math.atan2(b.y - a.y, b.x - a.x) * 180) / Math.PI;
            return (
              <Box
                key={`edge-${index}`}
                modifiers={[
                  width(baseLength),
                  height(1),
                  graphicsLayer({
                    translationX: animated(
                      (a.x + b.x - baseLength) / 2,
                      motion,
                    ),
                    translationY: animated((a.y + b.y) / 2, motion),
                    rotationZ: animated(angle, motion),
                    scaleX: animated(length / baseLength, motion),
                    alpha: animated(
                      connected ? 0.1 : 0.025,
                      tween({ durationMillis: duration }),
                    ),
                  }),
                  background(palette.onPrimaryContainer),
                ]}
              />
            );
          })}
        {ready &&
          points.map((point, index) => (
            <Box
              key={`node-${index}`}
              modifiers={[
                graphicsLayer({
                  translationX: animated(point.x - starSize(index) / 2, motion),
                  translationY: animated(point.y - starSize(index) / 2, motion),
                  alpha: animated(
                    starAlpha(index, phase, connected),
                    tween({ durationMillis: duration, easing: "ease" }),
                  ),
                }),
                size(starSize(index), starSize(index)),
                clip(Shapes.RoundedCorner(5)),
                background(palette.onPrimaryContainer),
              ]}
            />
          ))}
      </Box>
    </Box>
  );
}
