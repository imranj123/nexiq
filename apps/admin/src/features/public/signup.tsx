import { useQuery } from "@tanstack/react-query";
import { CircleCheck, CircleX, Loader2, MailCheck } from "lucide-react";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { client, unwrap } from "@/api/client";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { toast } from "@/components/ui/toast";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { AuthLayout, errorText } from "@/features/auth/auth-layout";
import { formatMoney } from "@/lib/format";
import { hostConfig } from "@/lib/host";
import { useUrlToken } from "@/lib/url-token";

/** A suggested address from a name: lower case, hyphens, 40 characters. */
function slugify(name: string): string {
  return name
    .toLowerCase()
    .normalize("NFKD")
    .replace(/[̀-ͯ]/g, "")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 40)
    .replace(/-+$/, "");
}

function useDebounced<T>(value: T, ms = 300): T {
  const [v, setV] = useState(value);
  useEffect(() => {
    const t = setTimeout(() => setV(value), ms);
    return () => clearTimeout(t);
  }, [value, ms]);
  return v;
}

declare global {
  interface Window {
    turnstile?: {
      render: (el: HTMLElement, opts: Record<string, unknown>) => string;
      reset: (id?: string) => void;
      remove: (id?: string) => void;
    };
  }
}

const TURNSTILE_SRC = "https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit";

function loadTurnstile(): Promise<void> {
  if (window.turnstile) return Promise.resolve();
  return new Promise((resolve, reject) => {
    const existing = document.querySelector<HTMLScriptElement>(`script[src="${TURNSTILE_SRC}"]`);
    const script = existing ?? document.createElement("script");
    script.addEventListener("load", () => resolve());
    script.addEventListener("error", () => reject(new Error("The challenge could not load.")));
    if (!existing) {
      script.src = TURNSTILE_SRC;
      script.async = true;
      document.head.appendChild(script);
    }
  });
}

/** Cloudflare's "are you a person" check; calls onToken with each solved token. */
function Turnstile({ siteKey, onToken }: { siteKey: string; onToken: (t: string) => void }) {
  const box = useRef<HTMLDivElement>(null);
  const [failed, setFailed] = useState("");
  useEffect(() => {
    let id: string | undefined;
    let gone = false;
    loadTurnstile()
      .then(() => {
        if (gone || !box.current || !window.turnstile) return;
        id = window.turnstile.render(box.current, {
          sitekey: siteKey,
          callback: onToken,
          "expired-callback": () => onToken(""),
          "error-callback": () => onToken(""),
        });
      })
      .catch((err: unknown) => setFailed(err instanceof Error ? err.message : String(err)));
    return () => {
      gone = true;
      if (id) window.turnstile?.remove(id);
    };
  }, [siteKey, onToken]);
  return (
    <div>
      <div ref={box} />
      {failed && <p className="text-sm text-destructive">{failed}</p>}
    </div>
  );
}

function SlugStatus({ slug }: { slug: string }) {
  const q = useDebounced(slug);
  const check = useQuery({
    queryKey: ["signup", "slug", q],
    queryFn: () => unwrap(client.GET("/v1/signup/slugs/{slug}", { params: { path: { slug: q } } })),
    enabled: q.length >= 3,
    staleTime: 10_000,
  });
  if (q.length < 3) return null;
  if (check.isPending) return <p className="text-xs text-muted-foreground">Checking…</p>;
  if (check.data?.available)
    return (
      <p className="flex items-center gap-1 text-xs text-success">
        <CircleCheck className="size-3.5" /> Available
      </p>
    );
  return (
    <p className="flex items-center gap-1 text-xs text-destructive">
      <CircleX className="size-3.5" />
      {check.data?.reason === "invalid"
        ? "Use 3–40 lower-case letters, digits and hyphens."
        : "Taken. Try another."}
    </p>
  );
}

/** app./signup: create an organization. Nothing exists until the email is confirmed. */
export function SignupPage() {
  const signup = hostConfig().signup;
  const plans = useQuery({
    queryKey: ["signup", "plans"],
    queryFn: () => unwrap(client.GET("/v1/signup/plans")),
    enabled: !!signup,
  });
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [orgName, setOrgName] = useState("");
  const [slug, setSlug] = useState("");
  const [slugEdited, setSlugEdited] = useState(false);
  const [plan, setPlan] = useState("");
  const [terms, setTerms] = useState(false);
  const [captcha, setCaptcha] = useState("");
  const [busy, setBusy] = useState(false);
  const [sentTo, setSentTo] = useState("");

  const chosen = plan || plans.data?.[0]?.id || "";
  const address = slugEdited ? slug : slugify(orgName);
  const needsCaptcha = !!signup?.turnstile_site_key;

  if (!signup) {
    return (
      <AuthLayout title="Signing up is closed" description="Contact NEXIQ sales for an account.">
        <Button asChild size="lg">
          <Link to="/login">Sign in</Link>
        </Button>
      </AuthLayout>
    );
  }
  if (sentTo) {
    return (
      <AuthLayout title="Check your email">
        <Alert variant="info" role="status">
          <MailCheck />
          <AlertDescription>
            We sent a link to {sentTo}. Open it within 24 hours to create {orgName}.
          </AlertDescription>
        </Alert>
      </AuthLayout>
    );
  }

  async function submit(e: FormEvent) {
    e.preventDefault();

    setBusy(true);
    try {
      const res = await unwrap(
        client.POST("/v1/signup", {
          body: {
            name: name.trim(),
            email: email.trim(),
            password,
            org_name: orgName.trim(),
            slug: address,
            plan: chosen || undefined,
            accept_terms: terms,
            terms_version: signup?.terms_version ?? "",
            captcha_token: captcha || undefined,
          },
        }),
      );
      setSentTo(res.email);
    } catch (err) {
      // A toast, so the form stays as it was to correct and send again.
      toast.error(errorText(err, "Couldn't sign you up"));
      if (needsCaptcha) {
        window.turnstile?.reset();
        setCaptcha("");
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <AuthLayout
      title="Create your organization"
      description="Start a free trial. Add a card when you add your first screen; nothing is charged until the trial ends."
      footer={
        <span>
          Already have an account?{" "}
          <Link to="/login" className="font-medium text-primary hover:underline">
            Sign in
          </Link>
        </span>
      }
    >
      <form className="grid gap-4" onSubmit={(e) => void submit(e)}>
        <div className="grid gap-2">
          <Label htmlFor="signup-name">Your name</Label>
          <Input
            id="signup-name"
            value={name}
            onChange={(e) => setName(e.target.value)}
            autoComplete="name"
            maxLength={120}
            required
          />
        </div>
        <div className="grid gap-2">
          <Label htmlFor="signup-email">Work email</Label>
          <Input
            id="signup-email"
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            autoComplete="email"
            required
          />
        </div>
        <div className="grid gap-2">
          <Label htmlFor="signup-password">Password</Label>
          <Input
            id="signup-password"
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            autoComplete="new-password"
            minLength={12}
            required
          />
          <p className="text-xs text-muted-foreground">At least 12 characters.</p>
        </div>
        <div className="grid gap-2">
          <Label htmlFor="signup-org">Organization</Label>
          <Input
            id="signup-org"
            value={orgName}
            onChange={(e) => setOrgName(e.target.value)}
            autoComplete="organization"
            maxLength={120}
            required
          />
        </div>
        <div className="grid gap-2">
          <Label htmlFor="signup-slug">Address</Label>
          <div className="flex items-center gap-1 text-sm">
            <Input
              id="signup-slug"
              value={address}
              onChange={(e) => {
                setSlugEdited(true);
                setSlug(e.target.value.toLowerCase());
              }}
              minLength={3}
              maxLength={40}
              className="font-mono"
              required
            />
            <span className="shrink-0 text-muted-foreground">
              .{window.location.host.replace(/^app\./, "")}
            </span>
          </div>
          <SlugStatus slug={address} />
        </div>
        {(plans.data?.length ?? 0) > 1 && (
          <fieldset className="grid gap-2">
            <legend className="mb-2 text-sm font-medium">Plan</legend>
            <RadioGroup value={chosen} onValueChange={setPlan}>
              {plans.data?.map((p) => (
                <Label
                  key={p.id}
                  htmlFor={`signup-plan-${p.id}`}
                  className="flex cursor-pointer items-start gap-3 rounded-xl border p-3 font-normal has-[[data-state=checked]]:border-primary"
                >
                  <RadioGroupItem id={`signup-plan-${p.id}`} value={p.id} className="mt-0.5" />
                  <span className="grid gap-0.5 text-sm">
                    <span className="font-medium">
                      {p.name} · {formatMoney(p.unit_amount_cents, p.currency)}
                      {p.pricing === "flat" ? " / " : " per screen / "}
                      {p.interval}
                    </span>
                    <span className="text-muted-foreground">
                      {p.trial_days > 0 ? `${p.trial_days}-day free trial. ` : ""}
                      {p.description}
                    </span>
                  </span>
                </Label>
              ))}
            </RadioGroup>
          </fieldset>
        )}
        <div className="flex items-start gap-3">
          <Checkbox
            id="signup-terms"
            checked={terms}
            onCheckedChange={(v) => setTerms(v === true)}
            className="mt-0.5"
          />
          <Label htmlFor="signup-terms" className="block text-sm leading-snug font-normal">
            I accept the{" "}
            <Link to="/terms" target="_blank" className="text-primary underline underline-offset-2">
              terms of service
            </Link>{" "}
            and the{" "}
            <Link
              to="/privacy"
              target="_blank"
              className="text-primary underline underline-offset-2"
            >
              privacy policy
            </Link>
            .
          </Label>
        </div>
        {needsCaptcha && <Turnstile siteKey={signup.turnstile_site_key!} onToken={setCaptcha} />}
        <Button
          type="submit"
          size="lg"
          className="rounded-full"
          disabled={busy || !terms || (needsCaptcha && !captcha)}
        >
          {busy && <Loader2 className="animate-spin" />} Create organization
        </Button>
      </form>
    </AuthLayout>
  );
}

/** app./signup/verify: the emailed link. Creates the organization and moves to it. */
export function SignupVerify() {
  const token = useUrlToken();
  const [error, setError] = useState("");
  const started = useRef(false);
  useEffect(() => {
    if (started.current) return;
    started.current = true;
    unwrap(client.POST("/v1/signup/verify", { body: { token } }))
      .then((done) => window.location.assign(done.url))
      .catch((err: unknown) => setError(errorText(err, "This link has expired.")));
  }, [token]);
  return (
    <AuthLayout title={error ? "Couldn't create the organization" : "Creating your organization…"}>
      {error ? (
        <>
          <Alert variant="destructive">
            <AlertDescription>{error}</AlertDescription>
          </Alert>
          <Button asChild size="lg">
            <Link to="/signup">Sign up again</Link>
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
