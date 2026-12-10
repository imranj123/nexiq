import { useEffect, useRef, useState } from "react";
import { HStack, RoundedRectangle, Text, TextField, ZStack, type TextFieldRef } from "@expo/ui/swift-ui";
import {
  autocorrectionDisabled,
  font,
  foregroundStyle,
  frame,
  keyboardType,
  strokeBorder,
  textContentType,
  textInputAutocapitalization,
  tint,
} from "@expo/ui/swift-ui/modifiers";
import { usePalette } from "@/theme/use-palette";

const BOX_GAP = 8;
const BOX_HEIGHT = 60;
const BOX_RADIUS = 14;

export interface CodeBoxesProps {
  length?: number;
  /** The width the row may take; the boxes share it evenly. */
  width: number;
  /** Fills the boxes on mount, e.g. a code read from the player. */
  initialValue?: string;
  autoFocus?: boolean;
  onChangeText: (value: string) => void;
  onComplete?: (value: string) => void;
}

/**
 * One-time-code entry as a row of boxes, one per character, the way iOS
 * verification screens draw it. A single field lies over the boxes and takes
 * the typing, so paste and the keyboard's one-time-code suggestion fill every
 * box at once. The next box to fill is outlined in the accent.
 */
export function CodeBoxes({
  length = 6,
  width,
  initialValue = "",
  autoFocus = true,
  onChangeText,
  onComplete,
}: CodeBoxesProps) {
  const palette = usePalette();
  const ref = useRef<TextFieldRef>(null);
  const [chars, setChars] = useState(clean(initialValue, length));
  const [focused, setFocused] = useState(false);

  useEffect(() => {
    if (initialValue) {
      void ref.current?.setText(clean(initialValue, length));
      onChangeText(clean(initialValue, length));
    }
    // Once, on mount, as `initialValue` promises.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    if (chars.length === length) onComplete?.(chars);
  }, [chars, length, onComplete]);

  const complete = chars.length === length;
  const boxWidth = Math.floor((width - BOX_GAP * (length - 1)) / length);
  // Exactly the boxes and their gaps, so no box is squeezed to make up a
  // rounding difference.
  const rowWidth = boxWidth * length + BOX_GAP * (length - 1);

  return (
    <ZStack modifiers={[frame({ width: rowWidth, height: BOX_HEIGHT })]}>
      <HStack spacing={BOX_GAP}>
        {Array.from({ length }, (_, index) => {
          const current = focused && !complete && index === chars.length;
          return (
            // One shape for the fill and the outline, so the outline follows
            // the box's own rounded corners.
            <ZStack key={index} modifiers={[frame({ width: boxWidth, height: BOX_HEIGHT })]}>
              {/* The system's translucent fill, so the boxes read on a page, a
                  card or a glass sheet, in either appearance. */}
              <RoundedRectangle
                cornerRadius={BOX_RADIUS}
                modifiers={[foregroundStyle({ type: "hierarchical", style: "quaternary" })]}
              />
              {current || complete ? (
                <RoundedRectangle
                  cornerRadius={BOX_RADIUS}
                  modifiers={[
                    foregroundStyle("#00000000"),
                    strokeBorder({
                      content: palette.primary,
                      style: { lineWidth: current ? 2 : 1.5 },
                      shape: "roundedRectangle",
                      cornerRadius: BOX_RADIUS,
                    }),
                  ]}
                />
              ) : null}
              <Text modifiers={[font({ size: 28, weight: "semibold", design: "rounded" })]}>{chars[index] ?? ""}</Text>
            </ZStack>
          );
        })}
      </HStack>
      {/* On top, so a tap anywhere on the boxes focuses it. */}
      <TextField
        ref={ref}
        autoFocus={autoFocus}
        maxLength={length}
        onFocusChange={setFocused}
        onTextChange={(next) => {
          const cleaned = clean(next, length);
          if (cleaned !== next) void ref.current?.setText(cleaned);
          setChars(cleaned);
          onChangeText(cleaned);
        }}
        modifiers={[
          frame({ width: rowWidth, height: BOX_HEIGHT }),
          // Transparent text and caret, not a low opacity: SwiftUI stops
          // hit-testing a nearly invisible view, so it never took a tap.
          foregroundStyle("#00000000"),
          tint("#00000000"),
          textInputAutocapitalization("characters"),
          autocorrectionDisabled(),
          keyboardType("ascii-capable"),
          textContentType("oneTimeCode"),
        ]}
      />
    </ZStack>
  );
}

function clean(value: string, length: number): string {
  return value.toUpperCase().replace(/[^A-Z0-9]/g, "").slice(0, length);
}
