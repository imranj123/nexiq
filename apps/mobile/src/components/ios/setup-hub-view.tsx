import { Circle, HStack, Image, Text, VStack, ZStack } from "@expo/ui/swift-ui";
import { font, foregroundStyle, frame, padding } from "@expo/ui/swift-ui/modifiers";
import type { SFSymbol } from "sf-symbols-typescript";
import { palette } from "@/theme/material";
import { SETUP_STEPS, type SetupHubViewProps } from "../setup-hub-view-types";
import {
  BigValue,
  Card,
  CardCaption,
  CardHeading,
  CardPage,
  CardRow,
  CardTitle,
  IconBubble,
  Spacer,
  headlineTint,
} from "./surfaces";
import { FILL } from "./shared";

const SYMBOLS: SFSymbol[] = ["wifi", "number"];

/**
 * The Setup hub for iOS, in the Fleet screen's language: a tinted glass card
 * that says what adding a screen takes, then each step as a numbered glass
 * card you tap to start.
 */
export function SetupHubView({ onOpen }: SetupHubViewProps) {
  return (
    <CardPage glow title="Add a Screen" subtitle="Two steps, once for each player">
      <Card tone="glass" glassTint={headlineTint()} spacing={14}>
        <CardRow>
          <VStack alignment="leading" spacing={2}>
            <CardCaption>New player</CardCaption>
            <BigValue value={String(SETUP_STEPS.length)} unit="steps" size={52} />
          </VStack>
          <Spacer />
          <IconBubble systemName="tv.badge.wifi" emphasis size={48} />
        </CardRow>
        <CardCaption>
          Power on the player first. It shows a pairing code and opens a NEXIQ-XXXX network to join.
        </CardCaption>
      </Card>

      <CardHeading title="Steps" />
      {SETUP_STEPS.map((step, index) => (
        <Card key={step.href} tone="glass" onPress={() => onOpen(step.href)} spacing={12}>
          <CardRow>
            <StepNumber value={index + 1} />
            <VStack alignment="leading" spacing={2}>
              <CardTitle>{step.title}</CardTitle>
              <HStack spacing={4}>
                <Image
                  systemName={SYMBOLS[index] ?? "circle"}
                  modifiers={[font({ textStyle: "caption2" }), foregroundStyle({ type: "hierarchical", style: "secondary" })]}
                />
                <CardCaption>{index === 0 ? "Over the player's own network" : "Code on the screen"}</CardCaption>
              </HStack>
            </VStack>
            <Spacer />
            <Image
              systemName="chevron.right"
              modifiers={[font({ textStyle: "footnote", weight: "semibold" }), foregroundStyle({ type: "hierarchical", style: "tertiary" })]}
            />
          </CardRow>
          <VStack modifiers={[frame({ maxWidth: FILL, alignment: "leading" }), padding({ leading: 50 })]}>
            <CardCaption>{step.meta}</CardCaption>
          </VStack>
        </Card>
      ))}
    </CardPage>
  );
}

/** The step's number in an accent circle. */
function StepNumber({ value }: { value: number }) {
  return (
    <ZStack modifiers={[frame({ width: 40, height: 40 })]}>
      <Circle modifiers={[foregroundStyle(palette.primary)]} />
      <Text modifiers={[font({ size: 18, weight: "bold", design: "rounded" }), foregroundStyle(palette.onPrimary)]}>
        {String(value)}
      </Text>
    </ZStack>
  );
}
