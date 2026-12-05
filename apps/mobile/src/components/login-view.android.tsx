import { useEffect } from "react";
import { Keyboard, KeyboardAvoidingView, StyleSheet, View } from "react-native";
import Animated, {
  Easing,
  Extrapolation,
  interpolate,
  useAnimatedStyle,
  useSharedValue,
  withTiming,
} from "react-native-reanimated";
import { Image } from "expo-image";
import { StatusBar } from "expo-status-bar";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import {
  Box,
  Column,
  Host,
  Icon,
  Image as ComposeImage,
  Row,
  Shape,
  Text,
  TextField,
} from "@expo/ui/jetpack-compose";
import { background, clip, fillMaxWidth, height, padding, Shapes, size, width } from "@expo/ui/jetpack-compose/modifiers";
import { typeScale } from "@/constants/m3";
import { resolvedScheme } from "@/theme/appearance";
import { usePalette } from "@/theme/use-palette";
import { M3Glow, M3SubmitButton } from "@/components/m3";
import type { LoginViewProps } from "./login-view-types";

/** How long the ground takes to cover or uncover the photo. */
const KEYBOARD_MS = 320;

/** A palette colour (`#rrggbb` or `#rrggbbaa`) at the given opacity, 0–1. */
function withAlpha(color: string, alpha: number): string {
  const channel = Math.round(Math.min(1, Math.max(0, alpha)) * 255)
    .toString(16)
    .padStart(2, "0");
  return `${color.slice(0, 7)}${channel}`;
}

/**
 * Text and field tones for the ground the photo fades into, which follows the
 * app's appearance: the page background, black in dark and light in light.
 * Read per render, like every palette colour.
 */
function tones(palette: typeof import("@/theme/material").palette) {
  const dark = resolvedScheme() === "dark";
  const ground = dark ? "#000000" : palette.background;
  const ink = dark ? "#ffffff" : palette.onSurface;
  return {
    dark,
    ground,
    ink,
    inkQuiet: dark ? "#ffffffb3" : palette.onSurfaceVariant,
    field: withAlpha(ink, dark ? 0.12 : 0.06),
    fieldFocused: withAlpha(ink, dark ? 0.18 : 0.1),
    dotIdle: withAlpha(ink, 0.3),
    // Clear over the top of the photo, then deepening into the ground behind
    // the copy, so the text keeps its contrast on any photo.
    scrim: `linear-gradient(to bottom, ${withAlpha(ground, 0)} 18%, ${withAlpha(ground, 0.5)} 32%, ${withAlpha(ground, 0.88)} 44%, ${ground} 56%)`,
  };
}

/**
 * Sign-in for Android, laid out like iOS's (`ios/login-view.tsx`): the
 * showcase photo fills the screen and fades into the page behind the copy, with
 * the controls on it. The controls are Material 3 Expressive: filled pill
 * fields, a page indicator whose current dot stretches into a pill, and the
 * kit's submit button that collapses into a loading indicator.
 *
 * The fade follows the app's appearance: into black in dark, into the light
 * page in light. The Material glow drifts behind the controls.
 */
export function LoginView({
  slides,
  current,
  onEmailChange,
  onPasswordChange,
  onSubmit,
  error,
  onDismissError,
}: LoginViewProps) {
  const palette = usePalette();
  const insets = useSafeAreaInsets();
  const slide = slides[current];
  const t = tones(palette);

  // 0 with the keyboard down, 1 with it up. Driven by the keyboard's own
  // show/hide events and eased on the UI thread.
  const typing = useSharedValue(0);
  useEffect(() => {
    const show = Keyboard.addListener("keyboardDidShow", () => {
      typing.value = withTiming(1, { duration: KEYBOARD_MS, easing: Easing.out(Easing.cubic) });
    });
    const hide = Keyboard.addListener("keyboardDidHide", () => {
      typing.value = withTiming(0, { duration: KEYBOARD_MS, easing: Easing.out(Easing.cubic) });
    });
    return () => {
      show.remove();
      hide.remove();
    };
  }, [typing]);
  const groundStyle = useAnimatedStyle(() => ({ opacity: typing.value }));
  // The glow keeps one full-screen area so its blobs never move; typing
  // only strengthens it as the ground covers the photo.
  const glowStyle = useAnimatedStyle(() => ({
    opacity: interpolate(typing.value, [0, 1], [0.85, 1], Extrapolation.CLAMP),
  }));

  // A failed attempt's message goes the moment the operator starts fixing it.
  const edited = (report: (value: string) => void) => (value: string) => {
    if (error) onDismissError();
    report(value);
  };

  return (
    <View style={[styles.screen, { backgroundColor: t.ground }]}>
      <StatusBar style={t.dark ? "light" : "dark"} />
      <Image
        source={slide.image}
        style={StyleSheet.absoluteFill}
        contentFit="cover"
        transition={{ duration: 600, effect: "cross-dissolve" }}
      />
      <View pointerEvents="none" style={[StyleSheet.absoluteFill, { experimental_backgroundImage: t.scrim }]} />
      {/* While typing, the fade grows to cover the whole photo, so the fields
          (pushed up by the keyboard) sit on the plain ground and stay
          readable; it recedes when the keyboard goes. */}
      <Animated.View
        pointerEvents="none"
        style={[StyleSheet.absoluteFill, { backgroundColor: t.ground }, groundStyle]}
      />
      {/* The Material glow drifts behind the controls, as on the other flows,
          and spreads to the whole screen with the ground while typing. */}
      <Animated.View pointerEvents="none" style={[styles.glow, glowStyle]}>
        <Host style={styles.fill} colorScheme={palette.scheme}>
          <M3Glow placement="login" intensity={t.dark ? 1.3 : 1} />
        </Host>
      </Animated.View>

      <KeyboardAvoidingView behavior="padding" style={styles.bottom}>
        <View style={{ paddingBottom: insets.bottom + 12 }}>
          <Host matchContents={{ vertical: true }} colorScheme={palette.scheme}>
            <Column
              modifiers={[fillMaxWidth(), padding(24, 0, 24, 0)]}
              horizontalAlignment="center"
              verticalArrangement={{ spacedBy: 20 }}
            >
              <Column horizontalAlignment="center" verticalArrangement={{ spacedBy: 10 }}>
                {/* The logo, not the wordmark: the mark in the ink of the ground. */}
                <ComposeImage
                  modifiers={[size(56, 56)]}
                  source={
                    t.dark
                      ? require("@/assets/images/logo-mark.png")
                      : require("@/assets/images/logo-mark-light.png")
                  }
                  contentScale="fit"
                  contentDescription="NEXIQ"
                />
                <Text style={{ ...typeScale.headlineMedium, textAlign: "center" }} color={t.ink}>
                  {slide.caption}
                </Text>
                <Text style={{ ...typeScale.bodyMedium, textAlign: "center" }} color={t.inkQuiet}>
                  Sign in to run every screen in your venue.
                </Text>
                <PageDots count={slides.length} current={current} idle={t.dotIdle} />
              </Column>

              <Column modifiers={[fillMaxWidth()]} verticalArrangement={{ spacedBy: 12 }}>
                <PillField
                  label="Email"
                  icon={require("@/assets/icons/account_circle.xml")}
                  keyboard="email"
                  isError={!!error}
                  onChangeText={edited(onEmailChange)}
                />
                <PillField
                  label="Password"
                  icon={require("@/assets/icons/lock.xml")}
                  keyboard="password"
                  secure
                  isError={!!error}
                  onChangeText={edited(onPasswordChange)}
                  onSubmit={() => void onSubmit()}
                />
                {error ? (
                  <Text style={{ ...typeScale.bodyMedium, textAlign: "center" }} color={palette.error}>
                    {error}
                  </Text>
                ) : null}
              </Column>

              <M3SubmitButton title="Sign in" onPress={onSubmit} />
            </Column>
          </Host>
        </View>
      </KeyboardAvoidingView>
    </View>
  );
}

/**
 * A Material 3 filled text field in a pill, tinted for the dark photo ground:
 * a translucent white container, no underline, white text.
 */
function PillField({
  label,
  icon,
  keyboard,
  secure,
  isError,
  onChangeText,
  onSubmit,
}: {
  label: string;
  icon: number;
  keyboard: "email" | "password";
  secure?: boolean;
  isError?: boolean;
  onChangeText: (value: string) => void;
  onSubmit?: () => void;
}) {
  const palette = usePalette();
  // No `value` state: see `M3Field`. The native field owns its text.
  const t = tones(palette);
  return (
    <TextField
      modifiers={[fillMaxWidth()]}
      singleLine
      isError={isError}
      shape={Shape.Pill({})}
      visualTransformation={secure ? "password" : "none"}
      colors={{
        focusedContainerColor: t.fieldFocused,
        unfocusedContainerColor: t.field,
        errorContainerColor: t.field,
        focusedIndicatorColor: "#00000000",
        unfocusedIndicatorColor: "#00000000",
        errorIndicatorColor: "#00000000",
        focusedTextColor: t.ink,
        unfocusedTextColor: t.ink,
        errorTextColor: t.ink,
        cursorColor: palette.primary,
        focusedLabelColor: t.inkQuiet,
        unfocusedLabelColor: t.inkQuiet,
        errorLabelColor: palette.error,
        focusedLeadingIconColor: t.inkQuiet,
        unfocusedLeadingIconColor: t.inkQuiet,
        errorLeadingIconColor: palette.error,
      }}
      onValueChange={onChangeText}
      keyboardOptions={{
        keyboardType: keyboard,
        capitalization: "none",
        autoCorrectEnabled: false,
        imeAction: onSubmit ? "go" : "next",
      }}
      keyboardActions={onSubmit ? { onGo: onSubmit } : undefined}
    >
      <TextField.LeadingIcon>
        <Icon source={icon} size={22} />
      </TextField.LeadingIcon>
      <TextField.Label>
        <Text>{label}</Text>
      </TextField.Label>
    </TextField>
  );
}

/** The current page is a stretched pill in the primary colour, the rest dots. */
function PageDots({ count, current, idle }: { count: number; current: number; idle: string }) {
  const palette = usePalette();
  return (
    <Row modifiers={[padding(0, 6, 0, 0)]} horizontalArrangement={{ spacedBy: 6 }}>
      {Array.from({ length: count }, (_, index) => (
        <Box
          key={`${index}-${index === current}`}
          modifiers={[
            width(index === current ? 22 : 8),
            height(8),
            clip(Shapes.RoundedCorner(4)),
            background(index === current ? palette.primary : idle),
          ]}
        />
      ))}
    </Row>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1 },
  bottom: { flex: 1, justifyContent: "flex-end" },
  fill: { flex: 1 },
  // The lower part, where the copy and fields sit, with its glow gathered in
  // the middle so it fades out inside its area rather than cut at an edge.
  // Full screen and fixed, so the blobs sit at the same place whether the
  // keyboard is up or not; `M3Glow placement="login"` puts them behind the
  // copy and fields.
  glow: { position: "absolute", top: 0, left: 0, right: 0, bottom: 0 },
});
