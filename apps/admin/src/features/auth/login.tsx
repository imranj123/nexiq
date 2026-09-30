import { KeyRound, Loader2 } from "lucide-react";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { Link, Navigate, useLocation, useNavigate } from "react-router-dom";
import { ApiError, client, unwrap, type Schemas } from "@/api/client";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { hostConfig } from "@/lib/host";
import { BootScreen, useMe, useRefreshMe } from "@/lib/session";
import { AuthLayout, errorText } from "./auth-layout";
import { OtpInput } from "./otp-input";
import { toast } from "@/components/ui/toast";
import { QR } from "./qr";

type LoginResult = Schemas["LoginResult"];

type Step =
  | { kind: "password" }
  | { kind: "code"; challenge: string; recovery: boolean }
  | { kind: "enroll"; challenge: string; secret: string; uri: string }
  | { kind: "recovery-codes"; codes: string[] };

const TITLES = {
  platform: {
    title: "Platform console",
    description: "Staff sign-in. A second factor is always required.",
  },
  public: { title: "Sign in", description: "Then choose the organization to open." },
  tenant: { title: "Sign in", description: undefined },
} as const;

/**
 * Signing in on any console: the password, then a second factor when the
 * account has one (or must set one up), then the recovery codes once.
 */
export function Login() {
  const { data: me, isPending } = useMe();
  const refreshMe = useRefreshMe();
  const navigate = useNavigate();
  const location = useLocation();
  const host = hostConfig();
  const [step, setStep] = useState<Step>({ kind: "password" });
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const state = location.state as { from?: string; pending?: LoginResult } | null;
  const from = state?.from ?? "/";
  // A sign-in handed over from another host that still needs a second
  // factor starts at that step.
  const resumed = useRef(false);
  useEffect(() => {
    if (resumed.current || !state?.pending) return;
    resumed.current = true;
    void next(state.pending).catch((err: unknown) => toast.error(errorText(err, "Sign-in failed")));
    // Once, on arrival.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  if (isPending) return <BootScreen />;
  if (me && step.kind !== "recovery-codes") return <Navigate to={from} replace />;

  if (host.kind === "api" || host.kind === "unknown") {
    return (
      <AuthLayout title="Open your organization's address">
        <Alert variant="info">
          <AlertDescription>
            The web consoles run on their own addresses. Set NEXIQ_BASE_DOMAIN on the cloud (for
            local development: nexiq.localhost) and open app.&lt;domain&gt;.
          </AlertDescription>
        </Alert>
      </AuthLayout>
    );
  }
  const heading =
    host.kind === "tenant"
      ? { title: "Sign in", description: host.slug ? `to ${host.slug}` : undefined }
      : TITLES[host.kind];

  async function next(result: LoginResult) {
    setCode("");
    switch (result.status) {
      case "signed_in":
        // Show the codes before the session loads, or the redirect for a
        // signed-in account would skip them.
        if (result.recovery_codes?.length)
          setStep({ kind: "recovery-codes", codes: result.recovery_codes });
        await refreshMe();
        if (!result.recovery_codes?.length) navigate(from, { replace: true });
        return;
      case "mfa_required":
        setStep({ kind: "code", challenge: result.challenge ?? "", recovery: false });
        return;
      case "mfa_enrollment_required": {
        const challenge = result.challenge ?? "";
        const e = await unwrap(client.POST("/v1/auth/mfa/enroll", { body: { challenge } }));
        setStep({ kind: "enroll", challenge, secret: e.secret, uri: e.otpauth_uri });
        return;
      }
    }
  }

  async function run(e: FormEvent, action: () => Promise<LoginResult>) {
    e.preventDefault();
    setBusy(true);
    try {
      await next(await action());
    } catch (err) {
      // A toast, so the form stays as it was to correct and send again.
      toast.error(errorText(err, "Sign-in failed"));
      if (err instanceof ApiError && err.code === "challenge_invalid")
        setStep({ kind: "password" });
    } finally {
      setBusy(false);
    }
  }

  const submit = (label: string) => (
    <Button type="submit" size="lg" className="w-full" disabled={busy}>
      {busy && <Loader2 className="animate-spin" />}
      {label}
    </Button>
  );

  if (step.kind === "code") {
    return (
      <AuthLayout
        title="Two-step sign-in"
        description={
          step.recovery
            ? "Enter one of the recovery codes you saved."
            : "Enter the code from your authenticator app."
        }
      >
        <form
          className="grid gap-4"
          onSubmit={(e) =>
            run(e, () =>
              unwrap(
                client.POST("/v1/auth/mfa", {
                  body: {
                    challenge: step.challenge,
                    ...(step.recovery ? { recovery_code: code.trim() } : { code }),
                  },
                }),
              ),
            )
          }
        >
          <div className="grid gap-2">
            <Label htmlFor="code">{step.recovery ? "Recovery code" : "Authentication code"}</Label>
            {step.recovery ? (
              <Input
                id="code"
                value={code}
                onChange={(e) => setCode(e.target.value)}
                autoComplete="off"
                required
              />
            ) : (
              <OtpInput id="code" value={code} onChange={setCode} />
            )}
          </div>
          {submit("Continue")}
          <Button
            variant="link"
            className="h-auto p-0"
            onClick={() => {
              setCode("");
              setStep({ ...step, recovery: !step.recovery });
            }}
          >
            {step.recovery ? "Use the authenticator app" : "Use a recovery code instead"}
          </Button>
        </form>
      </AuthLayout>
    );
  }

  if (step.kind === "enroll") {
    return (
      <AuthLayout
        title="Set up two-step sign-in"
        description="This account needs a second factor. Scan the code with an authenticator app, then enter the six digits it shows."
      >
        <form
          className="grid gap-4"
          onSubmit={(e) =>
            run(e, () =>
              unwrap(
                client.POST("/v1/auth/mfa/enroll/confirm", {
                  body: { challenge: step.challenge, code },
                }),
              ),
            )
          }
        >
          <div className="flex flex-col items-center gap-3 rounded-xl border bg-muted/40 p-4">
            <QR text={step.uri} label="QR code for your authenticator app" />
            <div className="text-center text-xs text-muted-foreground">
              Can't scan? Enter this key:
              <code className="mt-1 block font-mono text-sm break-all text-foreground select-all">
                {step.secret}
              </code>
            </div>
          </div>
          <div className="grid gap-2">
            <Label htmlFor="enroll-code">Code</Label>
            <OtpInput id="enroll-code" value={code} onChange={setCode} />
          </div>
          {submit("Turn on and sign in")}
        </form>
      </AuthLayout>
    );
  }

  if (step.kind === "recovery-codes") {
    return (
      <AuthLayout
        title="Save your recovery codes"
        description="Each works once, if you lose your authenticator. They won't be shown again."
      >
        <ul
          aria-label="Recovery codes"
          className="grid grid-cols-2 gap-2 rounded-xl border bg-muted/40 p-4 font-mono text-sm"
        >
          {step.codes.map((c) => (
            <li key={c} className="select-all">
              {c}
            </li>
          ))}
        </ul>
        <Button
          variant="outline"
          onClick={() => void navigator.clipboard?.writeText(step.codes.join("\n")).catch(() => {})}
        >
          Copy codes
        </Button>
        <Button size="lg" onClick={() => navigate(from, { replace: true })}>
          I saved them
        </Button>
      </AuthLayout>
    );
  }

  return (
    <AuthLayout
      title={heading.title}
      description={heading.description}
      footer={
        host.kind !== "platform" && (
          <div className="grid gap-2">
            <span>
              Don't know your organization's address?{" "}
              <a
                className="font-medium text-primary underline underline-offset-4"
                href={host.app_url ? `${host.app_url}find` : "/find"}
              >
                Find it
              </a>
            </span>
            {host.kind === "public" && host.signup && (
              <span>
                New to NEXIQ?{" "}
                <Link
                  to="/signup"
                  className="font-medium text-primary underline underline-offset-4"
                >
                  Create an organization
                </Link>
              </span>
            )}
          </div>
        )
      }
    >
      <form
        className="grid gap-4"
        onSubmit={(e) =>
          run(e, () => unwrap(client.POST("/v1/auth/login", { body: { email, password } })))
        }
      >
        <div className="grid gap-2">
          <Label htmlFor="email">Email</Label>
          <Input
            id="email"
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            autoComplete="username"
            required
          />
        </div>
        <div className="grid gap-2">
          <div className="flex items-center justify-between">
            <Label htmlFor="password">Password</Label>
            <Link to="/forgot-password" className="text-sm text-primary hover:underline">
              Forgot it?
            </Link>
          </div>
          <Input
            id="password"
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            autoComplete="current-password"
            required
          />
        </div>
        {submit("Sign in")}
        {host.kind === "platform" && (
          <p className="flex items-center gap-2 text-xs text-muted-foreground">
            <KeyRound className="size-3.5" aria-hidden="true" /> Every sign-in here is recorded.
          </p>
        )}
      </form>
    </AuthLayout>
  );
}
