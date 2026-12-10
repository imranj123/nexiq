import { useState } from "react";
import { Circle, Rectangle, ZStack } from "@expo/ui/swift-ui";
import {
  accessibilityHidden,
  Animation,
  animation,
  clipped,
  foregroundStyle,
  frame,
  offset,
  onGeometryChange,
  opacity,
  rotationEffect,
} from "@expo/ui/swift-ui/modifiers";
import {
  LINKS,
  particleTargets,
  starSize,
  starAlpha,
} from "../fleet-particles";
import { useFleetSignal } from "../use-fleet-signal";
import { FILL } from "./shared";

export function FleetSignal({
  onlineIds,
  loading,
}: {
  onlineIds: string[];
  loading: boolean;
}) {
  const { phase, connected, reduced } = useFleetSignal(onlineIds, loading);
  const [bounds, setBounds] = useState({ width: 0, height: 0 });
  const ready = bounds.width > 0 && bounds.height > 0;
  const points = particleTargets(
    bounds.width,
    bounds.height,
    phase,
    reduced,
  ).map((point) => ({
    x: point.x - bounds.width / 2,
    y: point.y - bounds.height / 2,
  }));
  return (
    <ZStack
      modifiers={[
        frame({ maxWidth: FILL, maxHeight: FILL }),
        clipped(),
        accessibilityHidden(),
        onGeometryChange((next) =>
          setBounds((current) =>
            current.width === next.width && current.height === next.height
              ? current
              : { width: next.width, height: next.height },
          ),
        ),
      ]}
    >
      <ZStack
        modifiers={[
          animation(
            Animation.easeInOut({ duration: reduced ? 0 : 6.4 }),
            phase,
          ),
        ]}
      >
        {ready &&
          LINKS.map(([from, to], index) => {
            const a = points[from],
              b = points[to];
            return (
              <Rectangle
                key={`edge-${index}`}
                modifiers={[
                  foregroundStyle({ type: "hierarchical", style: "primary" }),
                  frame({
                    width: Math.hypot(b.x - a.x, b.y - a.y),
                    height: 0.8,
                  }),
                  rotationEffect(
                    (Math.atan2(b.y - a.y, b.x - a.x) * 180) / Math.PI,
                  ),
                  offset({ x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 }),
                  opacity(connected ? 0.1 : 0.025),
                  animation(
                    Animation.easeInOut({
                      duration: reduced ? 0 : connected ? 0.3 : 6.4,
                    }),
                    connected,
                  ),
                ]}
              />
            );
          })}
        {ready &&
          points.map((point, index) => (
            <Circle
              key={`node-${index}`}
              modifiers={[
                foregroundStyle({ type: "hierarchical", style: "primary" }),
                frame({
                  width: starSize(index),
                  height: starSize(index),
                }),
                offset(point),
                opacity(starAlpha(index, phase, connected)),
                animation(
                  Animation.easeInOut({
                    duration: reduced ? 0 : connected ? 0.3 : 6.4,
                  }),
                  starAlpha(index, phase, connected),
                ),
              ]}
            />
          ))}
      </ZStack>
    </ZStack>
  );
}
