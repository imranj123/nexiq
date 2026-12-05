import { useEffect, useRef, useState } from "react";
import { useWindowDimensions } from "react-native";
import {
  SecureField,
  TextField,
  ZStack,
} from "@expo/ui/swift-ui";
import {
  autocorrectionDisabled,
  foregroundStyle,
  frame,
  keyboardType,
  onSubmit,
  padding,
  submitLabel,
  textContentType,
  textInputAutocapitalization,
} from "@expo/ui/swift-ui/modifiers";
import type { TextFieldRef } from "@expo/ui/swift-ui";
import { usePalette } from "@/theme/use-palette";
import type { M3CodeFieldProps, M3FieldProps } from "../../m3/types";
import { bare, FILL } from "../shared";
import { CodeBoxes } from "../code-boxes";

/**
 * How far the boxes sit in from the screen edge: the inset list's margin
 * (16) plus room to clear the row's rounded corners, which clip whatever
 * touches them.
 */
const LIST_INSET = 30;

/**
 * A plain field in a `Form` row, labelled by its placeholder — the Settings
 * and sign-in style. Consecutive fields land in one inset group, so Email and
 * Password read as a single block the way iOS draws them.
 */
export function M3Field({
  label,
  initialValue = "",
  onChangeText,
  keyboard = "text",
  secure,
  isError,
  onSubmit: submit,
}: M3FieldProps) {
  const palette = usePalette();
  const ref = useRef<TextFieldRef>(null);

  // `initialValue` is captured once, as the kit promises.
  useEffect(() => {
    if (initialValue) void ref.current?.setText(initialValue);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const modifiers = [
    ...(keyboard === "email"
      ? [keyboardType("email-address"), textContentType("emailAddress")]
      : keyboard === "password"
        ? [textContentType("password")]
        : keyboard === "number"
          ? [keyboardType("numeric")]
          : []),
    ...(keyboard === "email" || keyboard === "password"
      ? [textInputAutocapitalization("never"), autocorrectionDisabled()]
      : []),
    ...(isError ? [foregroundStyle(palette.error)] : []),
    ...(submit ? [submitLabel(secure ? "go" : "next"), onSubmit(submit)] : []),
  ];

  return secure ? (
    <SecureField
      ref={ref}
      placeholder={label}
      onTextChange={onChangeText}
      modifiers={modifiers}
    />
  ) : (
    <TextField
      ref={ref}
      placeholder={label}
      onTextChange={onChangeText}
      modifiers={modifiers}
    />
  );
}

/**
 * One-time-code entry as a row of boxes (`CodeBoxes`), floating on the grouped
 * background and sized to the list.
 */
export function M3CodeField({ length = 6, onChangeText, onComplete }: M3CodeFieldProps) {
  const { width } = useWindowDimensions();
  return (
    <ZStack modifiers={[...bare, frame({ maxWidth: FILL }), padding({ vertical: 8 })]}>
      <CodeBoxes
        length={length}
        width={width - LIST_INSET * 2}
        onChangeText={onChangeText}
        onComplete={onComplete ? () => onComplete() : undefined}
      />
    </ZStack>
  );
}
