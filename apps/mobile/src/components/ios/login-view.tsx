import { useAccessibilityPreferences } from "@/lib/use-accessibility-preferences";
import { useRef, useState } from "react";
import { KeyboardAvoidingView, StyleSheet, View } from "react-native";
import { Image } from "expo-image";
import { StatusBar } from "expo-status-bar";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import {
  Button,
  Capsule,
  HStack,
  Host,
  Image as Symbol,
  SecureField,
  ScrollView,
  Text,
  TextField,
  VStack,
  type SecureFieldRef,
  type TextFieldRef,
} from "@expo/ui/swift-ui";
import {
  Animation,
  background,
  shapes,
  animation,
  autocorrectionDisabled,
  buttonStyle,
  contentTransition,
  controlSize,
  font,
  foregroundStyle,
  frame,
  glassEffect,
  kerning,
  keyboardType,
  multilineTextAlignment,
  onSubmit,
  onTapGesture,
  padding,
  submitLabel,
  textContentType,
  textInputAutocapitalization,
  tint,
} from "@expo/ui/swift-ui/modifiers";
import { usePalette } from "@/theme/use-palette";
import type { LoginViewProps } from "../login-view-types";
import { ButtonSpinner } from "./shared";

/** SwiftUI clamps a frame to the width on offer, so this fills the row. */
const FILL = 100_000;

/**
 * The collapsed loader needs a beat to register before the auth gate navigates
 * away, the same hold the kit's submit button keeps.
 */
const SUBMIT_HOLD_MS = 1200;

/** Photo, caption and page dot change together, so a turn reads as one change. */
const TURN = Animation.easeInOut({ duration: 0.6 });

/**
 * Sign-in for iOS: the showcase photo fills the screen, fades into black
 * behind the copy, and the sign-in controls sit on it as Liquid Glass — the
 * welcome-screen idiom of Apple's own apps, rather than a form on a page.
 *
 * It is always dark. The photo sets the ground, so the controls take the dark
 * glass whatever the app's appearance, and the status bar stays light.
 */
export function LoginView({
  slides,
  current,
  onEmailChange,
  onPasswordChange,
  onSubmit: submit,
  error,
  onDismissError,
}: LoginViewProps) {
  const palette = usePalette();
  const { reducedMotion, reducedTransparency } = useAccessibilityPreferences();
  const insets = useSafeAreaInsets();
  const email = useRef<TextFieldRef>(null);
  const password = useRef<SecureFieldRef>(null);
  const [busy, setBusy] = useState(false);
  const slide = slides[current];
  const [viewport, setViewport] = useState(0);

  // A failed attempt's message goes the moment the operator starts fixing it.
  const edited = (report: (value: string) => void) => (value: string) => {
    if (error) onDismissError();
    report(value);
  };

  async function run() {
    if (busy) return;
    setBusy(true);
    const startedAt = Date.now();
    try {
      await submit();
    } finally {
      const elapsed = Date.now() - startedAt;
      if (elapsed < SUBMIT_HOLD_MS) {
        await new Promise((resolve) => setTimeout(resolve, SUBMIT_HOLD_MS - elapsed));
      }
      setBusy(false);
    }
  }

  // Not `interactive` glass: that is for controls you press, and it takes the
  // touch the text field needs to focus. A tap anywhere on the capsule focuses
  // its field instead, as a system text field's whole bezel does.
  const field = (focus: () => void) => [
    padding({ horizontal: 20, vertical: 16 }),
    reducedTransparency ? background("#1c1c1e", shapes.capsule()) : glassEffect({ glass: { variant: "regular" }, shape: "capsule" }),
    onTapGesture(focus),
  ];

  return (
    <View style={styles.screen}>
      <StatusBar style="light" />
      <Image
        source={slide.image}
        style={StyleSheet.absoluteFill}
        contentFit="cover"
        transition={reducedMotion ? 0 : { duration: 600, effect: "cross-dissolve" }}
      />
      <View pointerEvents="none" style={styles.scrim} />

      <KeyboardAvoidingView behavior="padding" style={styles.bottom}>
        <View style={{ flex: 1, paddingBottom: insets.bottom + 8, paddingTop: insets.top }} onLayout={event => setViewport(event.nativeEvent.layout.height - insets.top - insets.bottom - 8)}>
          <Host style={{ flex: 1 }} colorScheme="dark">
            <ScrollView>
            <VStack spacing={28} modifiers={[frame({ minHeight: Math.max(0, viewport), alignment: "bottom" }), padding({ horizontal: 24, vertical: 8 }), tint(palette.primary)]}>
              <VStack spacing={12}>
                <Text
                  modifiers={[
                    font({ textStyle: "footnote", weight: "semibold" }),
                    kerning(3),
                    foregroundStyle({ type: "hierarchical", style: "secondary" }),
                  ]}
                >
                  NEXIQ
                </Text>
                <Text
                  modifiers={[
                    font({ textStyle: "title", weight: "bold" }),
                    multilineTextAlignment("center"),
                    // Full width, so the outgoing and incoming captions share a
                    // centre while they crossfade — they wrap differently.
                    frame({ maxWidth: FILL }),
                    contentTransition("opacity"),
                    ...(!reducedMotion ? [animation(TURN, current)] : []),
                  ]}
                >
                  {slide.caption}
                </Text>
                <Text
                  modifiers={[
                    font({ textStyle: "subheadline" }),
                    multilineTextAlignment("center"),
                    foregroundStyle({ type: "hierarchical", style: "secondary" }),
                  ]}
                >
                  Sign in to run every screen in your venue.
                </Text>
                <HStack spacing={6} modifiers={[padding({ top: 6 }), ...(!reducedMotion ? [animation(TURN, current)] : [])]}>
                  {slides.map((_, index) => (
                    <Capsule
                      key={index}
                      modifiers={[
                        foregroundStyle(
                          index === current
                            ? palette.primary
                            : { type: "hierarchical", style: "tertiary" },
                        ),
                        frame({ width: index === current ? 20 : 7, height: 7 }),
                      ]}
                    />
                  ))}
                </HStack>
              </VStack>

              <VStack spacing={12}>
                <HStack spacing={12} modifiers={field(() => void email.current?.focus())}>
                  <Symbol systemName="envelope" modifiers={[foregroundStyle({ type: "hierarchical", style: "secondary" })]} />
                  <TextField
                    ref={email}
                    placeholder="Email"
                    onTextChange={edited(onEmailChange)}
                    modifiers={[
                      keyboardType("email-address"),
                      textContentType("emailAddress"),
                      textInputAutocapitalization("never"),
                      autocorrectionDisabled(),
                      submitLabel("next"),
                      onSubmit(() => void password.current?.focus()),
                    ]}
                  />
                </HStack>
                <HStack spacing={12} modifiers={field(() => void password.current?.focus())}>
                  <Symbol systemName="lock" modifiers={[foregroundStyle({ type: "hierarchical", style: "secondary" })]} />
                  <SecureField
                    ref={password}
                    placeholder="Password"
                    onTextChange={edited(onPasswordChange)}
                    modifiers={[
                      textContentType("password"),
                      submitLabel("go"),
                      onSubmit(() => void run()),
                    ]}
                  />
                </HStack>
                {error ? (
                  <Text
                    modifiers={[
                      font({ textStyle: "footnote" }),
                      multilineTextAlignment("center"),
                      foregroundStyle(palette.error),
                    ]}
                  >
                    {error}
                  </Text>
                ) : null}
              </VStack>

              <Button
                onPress={() => void run()}
                modifiers={[buttonStyle("glassProminent"), controlSize("extraLarge")]}
              >
                {busy ? (
                  <ButtonSpinner />
                ) : (
                  <Text modifiers={[frame({ maxWidth: FILL }), font({ weight: "semibold" })]}>
                    Sign in
                  </Text>
                )}
              </Button>
            </VStack>
            </ScrollView>
          </Host>
        </View>
      </KeyboardAvoidingView>
    </View>
  );
}

const styles = StyleSheet.create({
  // Black, not the palette: the photo is the ground here in either appearance.
  screen: { flex: 1, backgroundColor: "#000" },
  // Clear over the top of the photo, then deepening to black behind the copy
  // so white text keeps its contrast on any photo.
  scrim: {
    ...StyleSheet.absoluteFill,
    experimental_backgroundImage:
      "linear-gradient(to bottom, rgba(0,0,0,0) 18%, rgba(0,0,0,0.5) 32%, rgba(0,0,0,0.88) 44%, #000 56%)",
  },
  bottom: { flex: 1, justifyContent: "flex-end" },
});
