import {
  M3Glow,
  M3HeroCarousel,
  M3Screen,
  M3Steps,
  M3SubmitButton,
} from "@/components/m3";
import { M3Field } from "@/components/m3/fields";
import type { LoginViewProps } from "./login-view-types";

/**
 * Sign-in for Android (and web): the Material 3 Expressive flow — a shape-clipped
 * hero carousel over outlined fields, with the submit button pinned below.
 * iOS draws its own, in `ios/login-view.tsx`.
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
  return (
    <M3Screen
      backdrop={<M3Glow />}
      snackbar={{ message: error, onDismiss: onDismissError }}
      title="NEXIQ"
      subtitle={slides[current].caption}
      header={
        <>
          <M3HeroCarousel slides={slides} current={current} size={290} />
          <M3Steps count={slides.length} current={current} gap={40} />
        </>
      }
      footer={<M3SubmitButton title="Sign in" onPress={onSubmit} />}
    >
      <M3Field label="Email" keyboard="email" onChangeText={onEmailChange} isError={!!error} />
      <M3Field
        label="Password"
        keyboard="password"
        secure
        onChangeText={onPasswordChange}
        isError={!!error}
        onSubmit={() => void onSubmit()}
      />
    </M3Screen>
  );
}
