import { useCallback, useEffect, useState } from "react";
import { useAuth } from "@/lib/auth";
import { LoginView } from "@/components/login-view";
import type { LoginSlide } from "@/components/login-view-types";

/**
 * The shape and the photo advance together, so each turn of the carousel reads
 * as one change rather than two.
 */
const SHOWCASE: readonly LoginSlide[] = [
  {
    image: require("@/assets/images/signage/menu-boards.jpg"),
    shape: "cookie",
    caption: "Menu boards that change with the daypart",
  },
  {
    image: require("@/assets/images/signage/pretzel-bar.jpg"),
    shape: "clover",
    caption: "One playlist, every counter screen",
  },
  {
    image: require("@/assets/images/signage/cafe-counter.jpg"),
    shape: "burst",
    caption: "Publish from your phone, live in seconds",
  },
];

const ROTATE_MS = 4200;

/**
 * A successful sign-in changes the session, and the auth gate navigates away
 * the moment it does — so the collapsed loader has to be given its moment
 * before that, not after.
 */
const SIGN_IN_PAUSE_MS = 1100;

export default function LoginScreen() {
  const { signIn } = useAuth();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [slide, setSlide] = useState(0);

  useEffect(() => {
    const timer = setInterval(
      () => setSlide((current) => (current + 1) % SHOWCASE.length),
      ROTATE_MS,
    );
    return () => clearInterval(timer);
  }, []);

  const handleLogin = useCallback(async () => {
    setError("");
    try {
      await new Promise((resolve) => setTimeout(resolve, SIGN_IN_PAUSE_MS));
      await signIn(email.trim(), password);
    } catch (err) {
      // Swallowed on purpose: the banner reports it and the button expands
      // again once this settles.
      setError(err instanceof Error ? err.message : "Login failed");
    }
  }, [email, password, signIn]);

  // Each platform draws sign-in its own way; on iOS Metro resolves
  // `@/components/login-view` to `components/ios/login-view.tsx`.
  return (
    <LoginView
      slides={SHOWCASE}
      current={slide}
      onEmailChange={setEmail}
      onPasswordChange={setPassword}
      onSubmit={handleLogin}
      error={error}
      onDismissError={() => setError("")}
    />
  );
}
