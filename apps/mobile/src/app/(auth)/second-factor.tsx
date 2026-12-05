import { usePaletteRevision } from "@/theme/palette-revision";
import { useState } from "react";
import { Linking } from "react-native";
import { useAuth } from "@/lib/auth";
import { M3Button, M3Row, M3Screen, M3Section, M3SubmitButton } from "@/components/m3";
import { M3CodeField, M3Field } from "@/components/m3/fields";

const CODE_LENGTH = 6;

/**
 * The second step of signing in: a code from the authenticator, a recovery
 * code, or setting an authenticator up (owners, and members of organizations
 * that require it). New recovery codes are shown here once.
 */
export default function SecondFactorScreen() {
  usePaletteRevision();
  const { pending, recoveryCodes, submitCode, confirmEnrollment, dismissRecoveryCodes, cancelSignIn } =
    useAuth();
  const [code, setCode] = useState("");
  const [recovery, setRecovery] = useState(false);
  const [error, setError] = useState("");

  async function attempt(action: () => Promise<void>) {
    setError("");
    try {
      await action();
    } catch (err) {
      setError(err instanceof Error ? err.message : "That didn't work");
      if (err instanceof Error && "code" in err && err.code === "challenge_invalid") cancelSignIn();
    }
  }

  if (recoveryCodes) {
    return (
      <M3Screen
        title="Save your recovery codes"
        subtitle="Each works once, if you lose your authenticator. They won't be shown again."
      >
        <M3Section label="Recovery codes" />
        {recoveryCodes.map((c, index) => (
          <M3Row key={c} index={index} count={recoveryCodes.length} title={c} />
        ))}
        <M3Button title="I saved them" onPress={dismissRecoveryCodes} />
      </M3Screen>
    );
  }

  const snackbar = { message: error, onDismiss: () => setError("") };

  if (pending?.kind === "enroll") {
    return (
      <M3Screen
        title="Set up two-step sign-in"
        subtitle="This account needs a second factor. Add NEXIQ to an authenticator app, then enter the code it shows."
        onBack={cancelSignIn}
        snackbar={snackbar}
      >
        <M3Section label="Authenticator" />
        <M3Row index={0} count={1} title={pending.secret} caption="Setup key" />
        <M3Button
          title="Open authenticator app"
          variant="outlined"
          onPress={() => void Linking.openURL(pending.uri).catch(() => {})}
        />
        <M3Section label="Code" />
        <M3CodeField length={CODE_LENGTH} onChangeText={setCode} />
        <M3SubmitButton
          title="Turn on and sign in"
          disabled={code.length < CODE_LENGTH}
          onPress={() => attempt(() => confirmEnrollment(code))}
        />
      </M3Screen>
    );
  }

  return (
    <M3Screen
      title="Two-step sign-in"
      subtitle={
        recovery
          ? "Enter one of the recovery codes you saved."
          : "Enter the code from your authenticator app."
      }
      onBack={cancelSignIn}
      snackbar={snackbar}
    >
      {recovery ? (
        <M3Field key="recovery" label="Recovery code" onChangeText={setCode} />
      ) : (
        <M3CodeField key="code" length={CODE_LENGTH} onChangeText={setCode} />
      )}
      <M3SubmitButton
        title="Continue"
        disabled={recovery ? code.trim().length === 0 : code.length < CODE_LENGTH}
        onPress={() =>
          attempt(() => submitCode(recovery ? { recovery_code: code.trim() } : { code }))
        }
      />
      <M3Button
        title={recovery ? "Use the authenticator app" : "Use a recovery code"}
        variant="outlined"
        onPress={() => {
          setCode("");
          setRecovery(!recovery);
        }}
      />
    </M3Screen>
  );
}
