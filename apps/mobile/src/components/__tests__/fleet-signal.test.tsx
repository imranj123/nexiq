import { act, render } from "@testing-library/react-native";
import { expect, it, jest } from "@jest/globals";
import { FleetSignal } from "../fleet-signal.android";

jest.mock("../use-fleet-signal", () => ({
  useFleetSignal: () => ({ phase: false, connected: false, reduced: false }),
}));
jest.mock("@expo/ui/jetpack-compose", () => ({
  Box: ({
    modifiers,
    children,
  }: {
    modifiers: { star?: boolean; measure?: unknown }[];
    children?: import("react").ReactNode;
  }) =>
    require("react").createElement(
      require("react-native").View,
      {
        modifiers,
        testID: modifiers.some((modifier) => modifier.star)
          ? "star"
          : modifiers.some((modifier) => modifier.measure)
            ? "bounds"
            : "layer",
      },
      children,
    ),
}));
jest.mock("@expo/ui/jetpack-compose/modifiers", () => ({
  animated: (targetValue: number) => ({ targetValue }),
  tween: () => ({}),
  background: () => ({}),
  clip: () => ({}),
  height: () => ({}),
  width: () => ({}),
  size: () => ({ star: true }),
  graphicsLayer: (layer: object) => ({ layer }),
  matchParentSize: () => ({}),
  onSizeChanged: (measure: (size: object) => void) => ({ measure }),
  Shapes: { RoundedCorner: () => ({}) },
}));
it("places stars across the measured card on first composition instead of animating out of its corner", async () => {
  const view = await render(<FleetSignal onlineIds={[]} loading={false} />);
  const stars = () => view.queryAllByTestId("star");
  expect(stars()).toHaveLength(0);
  const measure = view
    .getByTestId("bounds")
    .props.modifiers.find(
      (modifier: { measure?: unknown }) => modifier.measure,
    ).measure;
  await act(() => measure({ width: 350, height: 180 }));
  const targets = stars().map(
    (node) =>
      node.props.modifiers.find(
        (modifier: { layer?: unknown }) => modifier.layer,
      ).layer,
  );
  expect(targets.length).toBeGreaterThan(20);
  expect(
    targets.every(
      (point) =>
        point.translationX.targetValue > 0 &&
        point.translationY.targetValue > 0,
    ),
  ).toBe(true);
  expect(
    targets.some(
      (point) =>
        point.translationX.targetValue > 300 &&
        point.translationY.targetValue > 140,
    ),
  ).toBe(true);
});
