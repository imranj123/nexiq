import { usePaletteRevision } from "@/theme/palette-revision";
import { useState } from "react";
import { useRouter } from "expo-router";
import { M3Button, M3Dialog, M3Row, M3Screen, M3Section } from "@/components/m3";
import { M3Field } from "@/components/m3/fields";
import { ApiError, deleteAccount } from "@/lib/api";
import { useAuth } from "@/lib/auth";

const WHAT_HAPPENS = [
  {
    title: "Your account is deleted for good",
    meta: "Your sign-in, second factor and memberships go. This can't be undone.",
  },
  {
    title: "Organizations only you belong to go too",
    meta: "Their screens are released and any subscription ends with the period you've paid for.",
  },
  {
    title: "Organizations others use stay",
    meta: "If you're their only owner, make someone else an owner first.",
  },
];

/**
 * Deleting the account from the app (App Store guideline 5.1.1(v)): what
 * happens, the password (and the authenticator code when there is one),
 * then a last confirmation.
 */
export default function DeleteAccountScreen() {
  usePaletteRevision();
  const router = useRouter();
  const { me, signOut } = useAuth();
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [needsCode, setNeedsCode] = useState(!!me?.mfa_enabled);
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [refused, setRefused] = useState("");

  async function run() {
    setBusy(true);
    setError("");
    try {
      await deleteAccount(password, needsCode ? code.trim() : undefined);
      // The session is already gone; this resets the app to sign-in.
      await signOut();
    } catch (err) {
      if (err instanceof ApiError && err.code === "last_owner") {
        setRefused(err.message);
      } else if (err instanceof ApiError && err.code === "invalid_code") {
        setNeedsCode(true);
        setError(code ? "That code isn't right." : "Enter the code from your authenticator app.");
      } else if (err instanceof ApiError && err.code === "invalid_credentials") {
        setError("That password isn't right.");
      } else {
        setError(err instanceof Error ? err.message : "Couldn't delete the account.");
      }
    } finally {
      setBusy(false);
    }
  }

  const ready = password.length > 0 && (!needsCode || code.trim().length >= 6);

  return (
    <M3Screen
      title="Delete account"
      subtitle={me?.email}
      onBack={router.back}
      busy={busy}
      snackbar={{ message: error, onDismiss: () => setError("") }}
      dialog={
        <>
          <M3Dialog
            visible={confirming}
            title="Delete your account?"
            message="Your account is deleted at once and can't be recovered."
            confirmLabel="Delete"
            destructive
            onConfirm={() => {
              setConfirming(false);
              void run();
            }}
            onDismiss={() => setConfirming(false)}
          />
          <M3Dialog
            visible={!!refused}
            title="Make someone else an owner first"
            message={refused}
            confirmLabel="OK"
            hideDismiss
            onConfirm={() => setRefused("")}
            onDismiss={() => setRefused("")}
          />
        </>
      }
    >
      <M3Section label="What happens" />
      {WHAT_HAPPENS.map((row, index) => (
        <M3Row key={row.title} index={index} count={WHAT_HAPPENS.length} title={row.title} meta={row.meta} />
      ))}

      <M3Section label="Confirm it's you" />
      <M3Field label="Password" keyboard="password" secure onChangeText={setPassword} />
      {needsCode ? <M3Field label="Authenticator code" keyboard="number" onChangeText={setCode} /> : null}
      <M3Button title="Delete account" variant="error" disabled={!ready || busy} onPress={() => setConfirming(true)} />
    </M3Screen>
  );
}
