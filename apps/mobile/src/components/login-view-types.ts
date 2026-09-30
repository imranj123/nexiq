import type { M3HeroShape } from "@/components/m3";

/** One turn of the sign-in showcase: a photo and the line that goes with it. */
export interface LoginSlide {
  /** `require()`d photo. */
  image: number;
  /** The Expressive shape Android clips the photo to. iOS shows it full bleed. */
  shape: M3HeroShape;
  caption: string;
}

/**
 * The sign-in screen's view. The route owns the state and the sign-in call;
 * each platform draws it in its own idiom (`login-view.tsx`, and
 * `ios/login-view.tsx` on iOS).
 */
export interface LoginViewProps {
  slides: readonly LoginSlide[];
  /** Zero-based index of the visible slide. */
  current: number;
  onEmailChange: (email: string) => void;
  onPasswordChange: (password: string) => void;
  /** Resolves when the attempt has finished, whether or not it succeeded. */
  onSubmit: () => Promise<void>;
  /** The last attempt's failure; empty when there is none. */
  error: string;
  onDismissError: () => void;
}
