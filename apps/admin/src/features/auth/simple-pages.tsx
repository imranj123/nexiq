import { CircleCheck, Loader2, MailCheck } from "lucide-react";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { Link, useNavigate } from "react-router-dom";
import { client, unwrap, type Schemas } from "@/api/client";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { toast } from "@/components/ui/toast";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useRefreshMe } from "@/lib/session";
import { useUrlToken } from "@/lib/url-token";
import { safeNext } from "@/lib/next";
import { AuthLayout, errorText } from "./auth-layout";

/**
 * Sends a form. A failure is a toast, so the form stays as it was to correct
 * and send again.
 */
function useSubmit() {
  const [busy, setBusy] = useState(false);
  async function submit(e: FormEvent, action: () => Promise<void>, fallback: string) {
    e.preventDefault();
    setBusy(true);
    try {
      await action();
    } catch (err) {
      toast.error(errorText(err, fallback));
    } finally {
      setBusy(false);
    }
  }
  return { busy, submit };
}

/** For a page that has nothing else to show (a broken link): inline, as it stays. */
function Failure({ error }: { error: string }) {
  if (!error) return null;
  return (
    <Alert variant="destructive">
      <AlertDescription>{error}</AlertDescription>
    </Alert>
  );
}

function Done({ children }: { children: React.ReactNode }) {
  return (
    <Alert variant="info" role="status">
      <MailCheck />
      <AlertDescription>{children}</AlertDescription>
    </Alert>
  );
}

const back = (
  <Link to="/login" className="font-medium text-primary hover:underline">
    Back to sign in
  </Link>
);

export function ForgotPassword() {
  const [email, setEmail] = useState("");
  const [sent, setSent] = useState(false);
  const { busy, submit } = useSubmit();
  return (
    <AuthLayout
      title="Reset your password"
      description="We'll email you a link to choose a new one."
      footer={back}
    >
      {sent ? (
        <Done>If an account uses {email}, we sent it a link. It works for an hour.</Done>
      ) : (
        <form
          className="grid gap-4"
          onSubmit={(e) =>
            submit(
              e,
              async () => {
                await unwrap(client.POST("/v1/auth/password/forgot", { body: { email } }));
                setSent(true);
              },
              "Couldn't send the email",
            )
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
          <Button type="submit" size="lg" disabled={busy}>
            {busy && <Loader2 className="animate-spin" />} Email me a link
          </Button>
        </form>
      )}
    </AuthLayout>
  );
}

export function ResetPassword() {
  const token = useUrlToken();
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [done, setDone] = useState(false);
  const { busy, submit } = useSubmit();
  const mismatch = confirm.length > 0 && confirm !== password;
  return (
    <AuthLayout title="Choose a new password">
      {done ? (
        <>
          <Alert variant="info" role="status">
            <CircleCheck />
            <AlertDescription>
              Your password is changed, and every other session is signed out.
            </AlertDescription>
          </Alert>
          <Button asChild size="lg">
            <Link to="/login">Sign in</Link>
          </Button>
        </>
      ) : (
        <form
          className="grid gap-4"
          onSubmit={(e) =>
            submit(
              e,
              async () => {
                if (mismatch) throw new Error("The passwords don't match.");
                await unwrap(
                  client.POST("/v1/auth/password/reset", {
                    body: { token, new_password: password },
                  }),
                );
                setDone(true);
              },
              "Couldn't change the password",
            )
          }
        >
          <div className="grid gap-2">
            <Label htmlFor="password">New password</Label>
            <Input
              id="password"
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              autoComplete="new-password"
              minLength={12}
              required
              aria-describedby="password-hint"
            />
            <p id="password-hint" className="text-xs text-muted-foreground">
              At least 12 characters. A phrase of a few words works well.
            </p>
          </div>
          <div className="grid gap-2">
            <Label htmlFor="confirm">Repeat it</Label>
            <Input
              id="confirm"
              type="password"
              value={confirm}
              onChange={(e) => setConfirm(e.target.value)}
              autoComplete="new-password"
              aria-invalid={mismatch}
              required
            />
          </div>
          <Failure error={!token ? "This link is incomplete. Open it again from the email." : ""} />
          <Button type="submit" size="lg" disabled={busy || !token}>
            {busy && <Loader2 className="animate-spin" />} Change password
          </Button>
        </form>
      )}
    </AuthLayout>
  );
}

export function VerifyEmail() {
  const token = useUrlToken();
  const [state, setState] = useState<"checking" | "done" | "failed">("checking");
  const [error, setError] = useState("");
  const started = useRef(false);
  useEffect(() => {
    if (started.current) return;
    started.current = true;
    unwrap(client.POST("/v1/auth/email/verify", { body: { token } }))
      .then(() => setState("done"))
      .catch((err: unknown) => {
        setError(errorText(err, "This link has expired."));
        setState("failed");
      });
  }, [token]);
  return (
    <AuthLayout title="Confirm your email">
      {state === "checking" && <p className="text-sm text-muted-foreground">Checking the link…</p>}
      {state === "done" && (
        <Alert variant="info" role="status">
          <CircleCheck />
          <AlertDescription>Your email address is confirmed.</AlertDescription>
        </Alert>
      )}
      <Failure error={state === "failed" ? error : ""} />
      <Button asChild size="lg">
        <Link to="/">Continue</Link>
      </Button>
    </AuthLayout>
  );
}

export function FindWorkspaces() {
  const [email, setEmail] = useState("");
  const [sent, setSent] = useState(false);
  const { busy, submit } = useSubmit();
  return (
    <AuthLayout
      title="Find your organizations"
      description="We'll email the addresses you can sign in at. Nothing is shown here."
      footer={back}
    >
      {sent ? (
        <Done>If {email} belongs to any organization, we emailed it the list.</Done>
      ) : (
        <form
          className="grid gap-4"
          onSubmit={(e) =>
            submit(
              e,
              async () => {
                await unwrap(client.POST("/v1/auth/find-workspaces", { body: { email } }));
                setSent(true);
              },
              "Couldn't send the email",
            )
          }
        >
          <div className="grid gap-2">
            <Label htmlFor="email">Email</Label>
            <Input
              id="email"
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              autoComplete="email"
              required
            />
          </div>
          <Button type="submit" size="lg" disabled={busy}>
            {busy && <Loader2 className="animate-spin" />} Email me the list
          </Button>
        </form>
      )}
    </AuthLayout>
  );
}

export function AcceptInvite() {
  const token = useUrlToken();
  const [invite, setInvite] = useState<Schemas["InviteInfo"] | null>(null);
  const [loadError, setLoadError] = useState("");
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const { busy, submit } = useSubmit();

  useEffect(() => {
    unwrap(client.GET("/v1/invites/{token}", { params: { path: { token } } }))
      .then(setInvite)
      .catch((err: unknown) => setLoadError(errorText(err, "This invitation has expired.")));
  }, [token]);

  const joining = invite?.org_name ?? "the NEXIQ platform team";
  return (
    <AuthLayout title={invite ? `Join ${joining}` : "Invitation"}>
      {!invite && !loadError && (
        <p className="text-sm text-muted-foreground">Loading the invitation…</p>
      )}
      <Failure error={loadError} />
      {invite && (
        <form
          className="grid gap-4"
          onSubmit={(e) =>
            submit(
              e,
              async () => {
                const { sign_in_url } = await unwrap(
                  client.POST("/v1/invites/{token}/accept", {
                    params: { path: { token } },
                    body: { password, ...(invite.account_exists ? {} : { name }) },
                  }),
                );
                window.location.assign(sign_in_url);
              },
              "Couldn't accept the invitation",
            )
          }
        >
          <p className="text-sm">
            <span className="font-medium">{invite.email}</span> is invited as{" "}
            <span className="font-medium">
              {invite.role ?? invite.platform_role?.replace("platform_", "")}
            </span>
            .
          </p>
          {!invite.account_exists && (
            <div className="grid gap-2">
              <Label htmlFor="name">Your name</Label>
              <Input
                id="name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                autoComplete="name"
                required
              />
            </div>
          )}
          <div className="grid gap-2">
            <Label htmlFor="password">
              {invite.account_exists ? "Your password" : "Choose a password"}
            </Label>
            <Input
              id="password"
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              autoComplete={invite.account_exists ? "current-password" : "new-password"}
              minLength={invite.account_exists ? undefined : 12}
              required
            />
          </div>
          <Button type="submit" size="lg" disabled={busy}>
            {busy && <Loader2 className="animate-spin" />} Accept invitation
          </Button>
        </form>
      )}
    </AuthLayout>
  );
}

/** Finishes a sign-in started on app. (or a support session from admin.). */
export function Handoff() {
  const refreshMe = useRefreshMe();
  const navigate = useNavigate();
  const [error, setError] = useState("");
  const started = useRef(false);
  useEffect(() => {
    if (started.current) return;
    started.current = true;
    const query = new URLSearchParams(window.location.search);
    const code = query.get("code") ?? "";
    const next = safeNext(query.get("next"));
    // The code is single-use; keep it out of history and referrers.
    window.history.replaceState(null, "", "/auth/handoff");
    unwrap(client.POST("/v1/auth/handoff", { body: { code } }))
      .then(async (result) => {
        if (result.status !== "signed_in") {
          // A second factor is due (a new owner sets one up): the sign-in
          // page carries on from the challenge.
          navigate("/login", { replace: true, state: { from: next, pending: result } });
          return;
        }
        await refreshMe();
        navigate(next, { replace: true });
      })
      .catch((err: unknown) => setError(errorText(err, "This sign-in link has expired.")));
  }, [navigate, refreshMe]);
  return (
    <AuthLayout title={error ? "Couldn't sign you in" : "Signing you in…"}>
      {error ? (
        <>
          <Failure error={error} />
          <Button asChild size="lg">
            <Link to="/login">Sign in</Link>
          </Button>
        </>
      ) : (
        <Loader2
          className="mx-auto size-6 animate-spin text-muted-foreground"
          aria-label="Loading"
        />
      )}
    </AuthLayout>
  );
}
