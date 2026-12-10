import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import {
  chooseOrg as apiChooseOrg,
  confirmMFAEnrollment,
  getMe,
  getSession,
  isNetworkError,
  loadSession,
  login as apiLogin,
  logout as apiLogout,
  onUnauthorized,
  startMFAEnrollment,
  verifyMFA,
  type AuthSession,
  type LoginResult,
  type MeResponse,
} from "@/lib/api";
import { completeOnboarding, hasCompletedOnboarding } from "@/lib/onboarding";
import { canNotifyNearby, resumeNearbyNotifications, stopNearbyNotifications } from "@/lib/nearby";
import { clearFleetSnapshot } from "@/components/fleet-widget";
import { cached, clearScreenCache, remember } from "@/lib/screen-cache";
import { forgetOrgBle } from "@/lib/ble/owner";

/** A sign-in waiting on its second factor. */
export type PendingSignIn =
  | { kind: "code"; challenge: string }
  | { kind: "enroll"; challenge: string; secret: string; uri: string };

/**
 * Where sign-in stands: no session; a second factor due (or new recovery
 * codes to show); an account that must pick an organization; or ready.
 */
export type AuthStage = "signed-out" | "second-factor" | "choose-org" | "signed-in";

interface AuthContextValue {
  ready: boolean;
  stage: AuthStage;
  session: AuthSession | null;
  me: MeResponse | null;
  pending: PendingSignIn | null;
  /** Shown once after an authenticator is set up; cleared by the operator. */
  recoveryCodes: string[] | null;
  /** False until the operator has been through the welcome flow. */
  onboarded: boolean;
  /** Marks onboarding done and updates routing in the same tick. */
  markOnboarded: () => Promise<void>;
  signIn: (email: string, password: string) => Promise<void>;
  submitCode: (code: { code?: string; recovery_code?: string }) => Promise<void>;
  confirmEnrollment: (code: string) => Promise<void>;
  dismissRecoveryCodes: () => void;
  /** Opens an organization; also how the operator switches between them. */
  chooseOrg: (slug: string) => Promise<void>;
  /** Abandons a sign-in waiting on its second factor. */
  cancelSignIn: () => void;
  signOut: () => Promise<void>;
  refreshMe: () => Promise<void>;
  /** Signed in, but the cloud couldn't be reached when the app opened. */
  offline: boolean;
  /** Tries the cloud again; resolves once it has answered or failed. */
  reconnect: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [ready, setReady] = useState(false);
  const [session, setSession] = useState<AuthSession | null>(null);
  const [me, setMe] = useState<MeResponse | null>(null);
  const [pending, setPending] = useState<PendingSignIn | null>(null);
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
  // Held here rather than read per-navigation, so completing onboarding cannot
  // race the redirect that follows it.
  const [onboarded, setOnboarded] = useState(true);
  const [offline, setOffline] = useState(false);

  const loadMe = useCallback(async (next: AuthSession | null) => {
    if (next?.scope !== "org") {
      setMe(null);
      return;
    }
    try {
      const fresh = await getMe();
      setMe(fresh);
      remember("me", fresh);
      setOffline(false);
    } catch (err) {
      // Unreachable: keep what was last known, and say so where there's
      // nothing to show. A stale token signs out through onUnauthorized.
      const unreachable = isNetworkError(err);
      setOffline(unreachable);
      if (!unreachable) setMe(null);
    }
  }, []);

  const reconnect = useCallback(() => loadMe(getSession()), [loadMe]);

  useEffect(() => {
    let cancelled = false;
    onUnauthorized(() => {
      setSession(null);
      setMe(null);
    });
    (async () => {
      const [loaded, seen] = await Promise.all([loadSession(), hasCompletedOnboarding()]);
      if (cancelled) return;
      setSession(loaded);
      setOnboarded(seen);
      // Open at once on what was last known, the way a phone app does, and
      // ask the cloud behind it: a slow network no longer holds the launch.
      setMe(loaded?.scope === "org" ? (cached<MeResponse>("me") ?? null) : null);
      setReady(true);
      void loadMe(loaded);
    })();
    return () => {
      cancelled = true;
      onUnauthorized(undefined);
    };
  }, [loadMe]);

  const markOnboarded = useCallback(async () => {
    await completeOnboarding();
    setOnboarded(true);
  }, []);

  const refreshMe = useCallback(async () => {
    const current = getSession();
    if (current?.scope !== "org") {
      setMe(null);
      return;
    }
    setMe(await getMe());
  }, []);

  /** Moves sign-in on to whatever step the cloud asked for. */
  const advance = useCallback(
    async (result: LoginResult) => {
      switch (result.status) {
        case "signed_in": {
          const next = getSession();
          setPending(null);
          if (result.recovery_codes?.length) setRecoveryCodes(result.recovery_codes);
          setSession(next);
          await loadMe(next);
          return;
        }
        case "mfa_required":
          setPending({ kind: "code", challenge: result.challenge ?? "" });
          return;
        case "mfa_enrollment_required": {
          const challenge = result.challenge ?? "";
          const enrollment = await startMFAEnrollment(challenge);
          setPending({
            kind: "enroll",
            challenge,
            secret: enrollment.secret,
            uri: enrollment.otpauth_uri,
          });
          return;
        }
      }
    },
    [loadMe],
  );

  const signIn = useCallback(
    async (email: string, password: string) => advance(await apiLogin(email, password)),
    [advance],
  );

  const submitCode = useCallback(
    async (code: { code?: string; recovery_code?: string }) => {
      if (!pending) return;
      await advance(await verifyMFA(pending.challenge, code));
    },
    [advance, pending],
  );

  const confirmEnrollment = useCallback(
    async (code: string) => {
      if (!pending) return;
      await advance(await confirmMFAEnrollment(pending.challenge, code));
    },
    [advance, pending],
  );

  const chooseOrg = useCallback(
    async (slug: string) => {
      clearFleetSnapshot();
      clearScreenCache();
      await advance(await apiChooseOrg(slug));
    },
    [advance],
  );

  const signOut = useCallback(async () => {
    await apiLogout();
    setSession(null);
    setMe(null);
    setPending(null);
    setRecoveryCodes(null);
    clearFleetSnapshot();
    clearScreenCache();
  }, []);

  // Started without a session (signed out elsewhere, a reinstall, an expired
  // token): the widget must not keep showing the last fleet it saw.
  useEffect(() => {
    if (ready && !session) {
      clearFleetSnapshot();
      clearScreenCache();
    }
  }, [ready, session]);

  // The beacon key is the organization's: a new session may be another's.
  useEffect(() => forgetOrgBle(), [session]);

  // "Screen nearby" notifications run only while someone who can add screens
  // is signed in; after a launch the radio's background scan starts again.
  useEffect(() => {
    if (!ready) return;
    if (!session || (me && !canNotifyNearby(me.role))) stopNearbyNotifications();
    else if (me && canNotifyNearby(me.role)) resumeNearbyNotifications();
  }, [ready, session, me]);

  const stage: AuthStage =
    pending || recoveryCodes
      ? "second-factor"
      : !session
        ? "signed-out"
        : session.scope !== "org"
          ? "choose-org"
          : "signed-in";

  const value = useMemo(
    () => ({
      ready,
      stage,
      session,
      me,
      pending,
      recoveryCodes,
      onboarded,
      markOnboarded,
      signIn,
      submitCode,
      confirmEnrollment,
      dismissRecoveryCodes: () => setRecoveryCodes(null),
      chooseOrg,
      cancelSignIn: () => setPending(null),
      signOut,
      refreshMe,
      offline: offline && stage === "signed-in",
      reconnect,
    }),
    [
      ready,
      stage,
      session,
      me,
      pending,
      recoveryCodes,
      onboarded,
      markOnboarded,
      signIn,
      submitCode,
      confirmEnrollment,
      chooseOrg,
      signOut,
      refreshMe,
      offline,
      reconnect,
    ],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error("useAuth must be used within AuthProvider");
  }
  return ctx;
}
