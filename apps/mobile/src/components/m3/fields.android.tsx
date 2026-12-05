import { useEffect, useRef, useState, type RefObject } from "react";
import {
  Column,
  OutlinedTextField,
  Row,
  Text,
  TextField,
  type TextFieldRef,
} from "@expo/ui/jetpack-compose";
import {
  alpha,
  background,
  clickable,
  clip,
  fillMaxWidth,
  height,
  padding,
  Shapes,
  weight,
  width,
} from "@expo/ui/jetpack-compose/modifiers";
import { corner, typeScale } from "@/constants/m3";
import { usePalette } from "@/theme/use-palette";
import type { M3CodeFieldProps, M3FieldProps } from "./types";

/**
 * A Material You palette follows the wallpaper and can change while the
 * app is running, so these are read per render. As a module constant they
 * would hold whatever the colours were at app start.
 */
function fieldColors(palette: typeof import("@/theme/material").palette) {
  return {
    focusedTextColor: palette.onSurface,
    unfocusedTextColor: palette.onSurface,
    focusedLabelColor: palette.primary,
    unfocusedLabelColor: palette.onSurfaceVariant,
    focusedIndicatorColor: palette.primary,
    unfocusedIndicatorColor: palette.outline,
    cursorColor: palette.primary,
    errorIndicatorColor: palette.error,
    errorLabelColor: palette.error,
    errorTextColor: palette.onSurface,
  } as const;
}

/**
 * Puts `text` into a field once Compose has registered `setText`. Calling it
 * from the first effect rejects — "No java handler registered for setText" —
 * because the view's Content block has not run yet. A rejection here is an
 * uncaught promise, which is the red console error.
 */
function fillWhenReady(ref: RefObject<TextFieldRef | null>, text: string) {
  if (!text) return;
  let gone = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const apply = (left: number) => {
    if (gone) return;
    const field = ref.current;
    if (!field) {
      if (left > 0) timer = setTimeout(() => apply(left - 1), 40);
      return;
    }
    void field.setText(text).catch(() => {
      if (!gone && left > 0) timer = setTimeout(() => apply(left - 1), 40);
    });
  };
  apply(12);
  return () => {
    gone = true;
    if (timer) clearTimeout(timer);
  };
}

/** A Material 3 outlined field for use inside a screen's Compose tree. */
export function M3Field({
  label,
  initialValue = "",
  onChangeText,
  keyboard = "text",
  secure,
  isError,
  onSubmit,
}: M3FieldProps) {
  const palette = usePalette();
  // No `value` state: the native field owns its text. A JS-held state object
  // is released on unmount before @expo/ui stops setting it on the view, so a
  // theme change (which remounts the navigator) logged "Cannot use shared
  // object that was already released". The starting text is set once instead.
  const ref = useRef<TextFieldRef>(null);
  useEffect(
    () => fillWhenReady(ref, initialValue),
    // Once, on mount, as `initialValue` promises.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [],
  );

  return (
    <OutlinedTextField
      ref={ref}
      modifiers={[fillMaxWidth(), padding(0, 0, 0, 12)]}
      singleLine
      isError={isError}
      visualTransformation={secure ? "password" : "none"}
      colors={fieldColors(palette)}
      onValueChange={onChangeText}
      keyboardOptions={{
        keyboardType: keyboard,
        capitalization: keyboard === "email" ? "none" : "sentences",
        autoCorrectEnabled: false,
        imeAction: onSubmit ? "done" : "next",
      }}
      keyboardActions={onSubmit ? { onDone: onSubmit } : undefined}
    >
      <OutlinedTextField.Label>
        <Text>{label}</Text>
      </OutlinedTextField.Label>
    </OutlinedTextField>
  );
}

/**
 * One-time-code entry: a row of character cells backed by a single hidden
 * field, so the platform keyboard and paste both behave normally.
 */
export function M3CodeField({
  length = 6,
  onChangeText,
  onComplete,
}: M3CodeFieldProps) {
  const palette = usePalette();
  const fieldRef = useRef<TextFieldRef>(null);
  const [chars, setChars] = useState("");

  useEffect(() => {
    if (chars.length === length) onComplete?.();
  }, [chars, length, onComplete]);

  const cells = Array.from({ length }, (_, i) => chars[i] ?? "");

  return (
    <Column modifiers={[fillMaxWidth(), padding(0, 0, 0, 12)]}>
      {/* The real input is collapsed to a 1x1 point so it takes no layout
          space; the cells below are the visible control. */}
      <TextField
        ref={fieldRef}
        modifiers={[height(1), width(1), alpha(0)]}
        singleLine
        maxLength={length}
        autoFocus
        keyboardOptions={{ capitalization: "characters", autoCorrectEnabled: false }}
        onValueChange={(next) => {
          const cleaned = next.toUpperCase().replace(/[^A-Z0-9]/g, "").slice(0, length);
          setChars(cleaned);
          onChangeText(cleaned);
        }}
      />
      <Row
        modifiers={[fillMaxWidth(), clickable(() => void fieldRef.current?.focus())]}
        horizontalArrangement={{ spacedBy: 8 }}
      >
        {cells.map((char, index) => (
          <Row
            key={index}
            modifiers={[
              weight(1),
              height(64),
              clip(Shapes.RoundedCorner(corner.large)),
              background(
                char ? palette.secondaryContainer : palette.surfaceContainerHigh,
              ),
            ]}
            horizontalArrangement="center"
            verticalAlignment="center"
          >
            <Text
              style={typeScale.headlineMedium}
              color={char ? palette.onSecondaryContainer : palette.onSurfaceVariant}
            >
              {char || "·"}
            </Text>
          </Row>
        ))}
      </Row>
    </Column>
  );
}
