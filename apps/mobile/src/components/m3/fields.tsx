import { useEffect, useRef, useState, type ComponentRef } from "react";
import { Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { corner, typeScale } from "@/constants/m3";
import { palette } from "@/theme/material";
import type { M3CodeFieldProps, M3FieldProps } from "./types";

/** Outlined field for platforms without the Jetpack Compose kit. */
export function M3Field({
  label,
  initialValue = "",
  onChangeText,
  keyboard = "text",
  secure,
  isError,
  onSubmit,
}: M3FieldProps) {
  const [value, setValue] = useState(initialValue);
  return (
    <View style={styles.fieldWrap}>
      <Text style={[typeScale.labelMedium, { color: palette.onSurfaceVariant }]}>
        {label}
      </Text>
      <TextInput
        style={[
          styles.field,
          {
            color: palette.onSurface,
            borderColor: isError ? palette.error : palette.outline,
          },
        ]}
        value={value}
        onChangeText={(next) => {
          setValue(next);
          onChangeText(next);
        }}
        secureTextEntry={secure}
        autoCapitalize={keyboard === "email" ? "none" : "sentences"}
        keyboardType={keyboard === "email" ? "email-address" : "default"}
        onSubmitEditing={onSubmit}
      />
    </View>
  );
}

export function M3CodeField({ length = 6, onChangeText, onComplete }: M3CodeFieldProps) {
  const [chars, setChars] = useState("");
  const ref = useRef<ComponentRef<typeof TextInput>>(null);

  useEffect(() => {
    if (chars.length === length) onComplete?.();
  }, [chars, length, onComplete]);

  const cells = Array.from({ length }, (_, i) => chars[i] ?? "");

  return (
    <Pressable onPress={() => ref.current?.focus()} style={styles.codeRow}>
      <TextInput
        ref={ref}
        style={styles.hiddenInput}
        value={chars}
        maxLength={length}
        autoCapitalize="characters"
        autoFocus
        onChangeText={(next) => {
          const cleaned = next.toUpperCase().replace(/[^A-Z0-9]/g, "").slice(0, length);
          setChars(cleaned);
          onChangeText(cleaned);
        }}
      />
      {cells.map((char, index) => (
        <View
          key={index}
          style={[
            styles.cell,
            {
              backgroundColor: char
                ? palette.secondaryContainer
                : palette.surfaceContainerHigh,
            },
          ]}
        >
          <Text
            style={[
              typeScale.headlineMedium,
              { color: char ? palette.onSecondaryContainer : palette.onSurfaceVariant },
            ]}
          >
            {char || "·"}
          </Text>
        </View>
      ))}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  fieldWrap: { marginBottom: 12, gap: 4 },
  field: {
    borderWidth: 1,
    borderRadius: corner.large,
    paddingHorizontal: 16,
    minHeight: 56,
    fontSize: 16,
  },
  codeRow: { flexDirection: "row", gap: 8, marginBottom: 12 },
  hiddenInput: { position: "absolute", opacity: 0, height: 1, width: 1 },
  cell: {
    flex: 1,
    height: 64,
    borderRadius: corner.large,
    alignItems: "center",
    justifyContent: "center",
  },
});
