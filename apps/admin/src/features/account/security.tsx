import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Laptop, Loader2, LogOut, ShieldCheck, ShieldOff, Smartphone } from "lucide-react";
import { useState, type FormEvent } from "react";
import { client, unwrap, type Schemas } from "@/api/client";
import { ConfirmDialog } from "@/components/confirm-dialog";
import { ConnectedList, ConnectedRow } from "@/components/connected-list";
import { PageHeader } from "@/components/page-header";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { toast } from "@/components/ui/toast";
import { OtpInput } from "@/features/auth/otp-input";
import { QR } from "@/features/auth/qr";
import { formatRelative } from "@/lib/format";
import { meKey, useMe } from "@/lib/session";
import { YourData } from "./your-data";

const sessionsKey = ["account", "sessions"] as const;

function Profile() {
  const { data: me } = useMe();
  const qc = useQueryClient();
  const [name, setName] = useState<string>();
  const save = useMutation({
    mutationFn: (n: string) => unwrap(client.PATCH("/v1/account", { body: { name: n } })),
    meta: { success: "Profile saved" },
    onSuccess: () => qc.invalidateQueries({ queryKey: meKey }),
  });
  const resend = useMutation({
    mutationFn: () => unwrap(client.POST("/v1/account/email/verify")),
    meta: { success: "Check your inbox for the confirmation link" },
  });
  const value = name ?? me?.name ?? "";
  return (
    <Card>
      <CardHeader>
        <CardTitle>Profile</CardTitle>
        <CardDescription>How you appear to your team and in the audit trail.</CardDescription>
      </CardHeader>
      <CardContent>
        <form
          className="grid gap-4 sm:grid-cols-2"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate(value.trim());
          }}
        >
          <div className="grid gap-2">
            <Label htmlFor="profile-name">Name</Label>
            <Input
              id="profile-name"
              value={value}
              onChange={(e) => setName(e.target.value)}
              required
              maxLength={120}
            />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="profile-email">Email</Label>
            <div className="flex items-center gap-2">
              <Input
                id="profile-email"
                value={me?.email ?? ""}
                readOnly
                className="text-muted-foreground"
              />
              {me && !me.email_verified && (
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => resend.mutate()}
                  disabled={resend.isPending}
                >
                  Verify
                </Button>
              )}
            </div>
          </div>
          <div className="sm:col-span-2">
            <Button type="submit" disabled={save.isPending || !value.trim() || value === me?.name}>
              Save
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  );
}

function PasswordCard() {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [error, setError] = useState("");
  const qc = useQueryClient();
  const change = useMutation({
    mutationFn: () =>
      unwrap(
        client.POST("/v1/account/password", {
          body: { current_password: current, new_password: next },
        }),
      ),
    meta: { silent: true },
    onSuccess: () => {
      setCurrent("");
      setNext("");
      setError("");
      toast.success("Password changed", "Every other session was signed out.");
      void qc.invalidateQueries({ queryKey: sessionsKey });
    },
    onError: (err) => setError(err.message),
  });
  return (
    <Card>
      <CardHeader>
        <CardTitle>Password</CardTitle>
        <CardDescription>Changing it signs out every other session.</CardDescription>
      </CardHeader>
      <CardContent>
        <form
          className="grid gap-4 sm:grid-cols-2"
          onSubmit={(e) => {
            e.preventDefault();
            change.mutate();
          }}
        >
          <div className="grid gap-2">
            <Label htmlFor="current-password">Current password</Label>
            <Input
              id="current-password"
              type="password"
              autoComplete="current-password"
              value={current}
              onChange={(e) => setCurrent(e.target.value)}
              required
            />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="new-password">New password</Label>
            <Input
              id="new-password"
              type="password"
              autoComplete="new-password"
              minLength={12}
              value={next}
              onChange={(e) => setNext(e.target.value)}
              required
            />
          </div>
          {error && (
            <Alert variant="destructive" className="sm:col-span-2">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}
          <div className="sm:col-span-2">
            <Button type="submit" disabled={change.isPending}>
              {change.isPending && <Loader2 className="animate-spin" />} Change password
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  );
}

function RecoveryCodesDialog({ codes, onClose }: { codes: string[] | null; onClose: () => void }) {
  return (
    <Dialog open={!!codes} onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Your recovery codes</DialogTitle>
          <DialogDescription>
            Each works once if you lose your authenticator. Save them now: they won't be shown
            again.
          </DialogDescription>
        </DialogHeader>
        <ul
          aria-label="Recovery codes"
          className="grid grid-cols-2 gap-2 rounded-xl border bg-muted/40 p-4 font-mono text-sm"
        >
          {codes?.map((c) => (
            <li key={c} className="select-all">
              {c}
            </li>
          ))}
        </ul>
        <DialogFooter>
          <Button
            variant="outline"
            onClick={() =>
              void navigator.clipboard?.writeText(codes?.join("\n") ?? "").catch(() => {})
            }
          >
            Copy
          </Button>
          <Button onClick={onClose}>I saved them</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function TwoStep() {
  const { data: me } = useMe();
  const qc = useQueryClient();
  const [setup, setSetup] = useState<Schemas["MFASetup"] | null>(null);
  const [code, setCode] = useState("");
  const [codes, setCodes] = useState<string[] | null>(null);
  const [disabling, setDisabling] = useState(false);
  const [regenerating, setRegenerating] = useState(false);
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const refresh = () => qc.invalidateQueries({ queryKey: meKey });

  const start = useMutation({
    mutationFn: () => unwrap(client.POST("/v1/account/mfa")),
    onSuccess: (s) => {
      setCode("");
      setError("");
      setSetup(s);
    },
  });
  const confirm = useMutation({
    mutationFn: () =>
      unwrap(
        client.POST("/v1/account/mfa/confirm", {
          body: { setup_token: setup?.setup_token ?? "", code },
        }),
      ),
    meta: { silent: true },
    onSuccess: (r) => {
      setSetup(null);
      setCodes(r.recovery_codes);
      void refresh();
    },
    onError: (err) => setError(err.message),
  });
  const disable = useMutation({
    mutationFn: () => unwrap(client.POST("/v1/account/mfa/disable", { body: { password, code } })),
    meta: { silent: true, success: "Two-step sign-in is off" },
    onSuccess: () => {
      setDisabling(false);
      setPassword("");
      setCode("");
      void refresh();
    },
    onError: (err) => setError(err.message),
  });
  const regenerate = useMutation({
    mutationFn: () => unwrap(client.POST("/v1/account/mfa/recovery-codes", { body: { code } })),
    meta: { silent: true },
    onSuccess: (r) => {
      setRegenerating(false);
      setCode("");
      setCodes(r.recovery_codes);
    },
    onError: (err) => setError(err.message),
  });

  const submit = (e: FormEvent, action: () => void) => {
    e.preventDefault();
    setError("");
    action();
  };
  const enabled = me?.mfa_enabled;

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          Two-step sign-in
          {enabled ? <Badge variant="success">On</Badge> : <Badge variant="warning">Off</Badge>}
        </CardTitle>
        <CardDescription>
          A code from an authenticator app at each sign-in. Owners and platform staff always need
          it.
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-wrap gap-2">
        {enabled ? (
          <>
            <Button
              variant="outline"
              onClick={() => {
                setError("");
                setCode("");
                setRegenerating(true);
              }}
            >
              New recovery codes
            </Button>
            <Button
              variant="outline"
              onClick={() => {
                setError("");
                setCode("");
                setDisabling(true);
              }}
            >
              <ShieldOff /> Turn off
            </Button>
          </>
        ) : (
          <Button onClick={() => start.mutate()} disabled={start.isPending}>
            <ShieldCheck /> Set up
          </Button>
        )}
      </CardContent>

      <Dialog open={!!setup} onOpenChange={(o) => !o && setSetup(null)}>
        <DialogContent>
          <form className="grid gap-4" onSubmit={(e) => submit(e, () => confirm.mutate())}>
            <DialogHeader>
              <DialogTitle>Set up two-step sign-in</DialogTitle>
              <DialogDescription>
                Scan the code with an authenticator app, then enter the six digits it shows.
              </DialogDescription>
            </DialogHeader>
            {setup && (
              <div className="flex flex-col items-center gap-3 rounded-xl border bg-muted/40 p-4">
                <QR text={setup.otpauth_uri} label="QR code for your authenticator app" />
                <code className="font-mono text-sm break-all select-all">{setup.secret}</code>
              </div>
            )}
            <div className="grid gap-2">
              <Label htmlFor="setup-code">Code</Label>
              <OtpInput id="setup-code" value={code} onChange={setCode} />
            </div>
            {error && (
              <Alert variant="destructive">
                <AlertDescription>{error}</AlertDescription>
              </Alert>
            )}
            <DialogFooter>
              <Button type="submit" disabled={confirm.isPending || code.length !== 6}>
                Turn on
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog
        open={disabling || regenerating}
        onOpenChange={(o) => {
          if (!o) {
            setDisabling(false);
            setRegenerating(false);
          }
        }}
      >
        <DialogContent>
          <form
            className="grid gap-4"
            onSubmit={(e) => submit(e, () => (disabling ? disable.mutate() : regenerate.mutate()))}
          >
            <DialogHeader>
              <DialogTitle>
                {disabling ? "Turn off two-step sign-in" : "New recovery codes"}
              </DialogTitle>
              <DialogDescription>
                {disabling
                  ? "Confirm with your password and a code from your authenticator."
                  : "The old codes stop working. Confirm with a code from your authenticator."}
              </DialogDescription>
            </DialogHeader>
            {disabling && (
              <div className="grid gap-2">
                <Label htmlFor="mfa-password">Password</Label>
                <Input
                  id="mfa-password"
                  type="password"
                  autoComplete="current-password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  required
                />
              </div>
            )}
            <div className="grid gap-2">
              <Label htmlFor="mfa-code">Code</Label>
              <OtpInput id="mfa-code" value={code} onChange={setCode} />
            </div>
            {error && (
              <Alert variant="destructive">
                <AlertDescription>{error}</AlertDescription>
              </Alert>
            )}
            <DialogFooter>
              <Button
                type="submit"
                variant={disabling ? "destructive" : "default"}
                disabled={disable.isPending || regenerate.isPending}
              >
                {disabling ? "Turn off" : "Create new codes"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <RecoveryCodesDialog codes={codes} onClose={() => setCodes(null)} />
    </Card>
  );
}

function describeAgent(ua: string): string {
  const browser = /Edg\//.test(ua)
    ? "Edge"
    : /Chrome\//.test(ua)
      ? "Chrome"
      : /Firefox\//.test(ua)
        ? "Firefox"
        : /Safari\//.test(ua)
          ? "Safari"
          : /Expo|okhttp|CFNetwork/.test(ua)
            ? "NEXIQ app"
            : "Unknown client";
  const os = /Windows/.test(ua)
    ? "Windows"
    : /Mac OS X/.test(ua)
      ? "macOS"
      : /Android/.test(ua)
        ? "Android"
        : /iPhone|iPad|iOS/.test(ua)
          ? "iOS"
          : /Linux/.test(ua)
            ? "Linux"
            : "";
  return os ? `${browser} on ${os}` : browser;
}

function Sessions() {
  const qc = useQueryClient();
  const [confirmAll, setConfirmAll] = useState(false);
  const sessions = useQuery({
    queryKey: sessionsKey,
    queryFn: () => unwrap(client.GET("/v1/account/sessions")),
  });
  const revoke = useMutation({
    mutationFn: (id: string) =>
      unwrap(client.DELETE("/v1/account/sessions/{id}", { params: { path: { id } } })),
    meta: { success: "Session ended" },
    onSuccess: () => qc.invalidateQueries({ queryKey: sessionsKey }),
  });
  const revokeOthers = useMutation({
    mutationFn: () => unwrap(client.POST("/v1/account/sessions/revoke-others")),
    onSuccess: (r) => {
      setConfirmAll(false);
      toast.success(`Signed out ${r.revoked} other ${r.revoked === 1 ? "session" : "sessions"}`);
      void qc.invalidateQueries({ queryKey: sessionsKey });
    },
  });
  const others = sessions.data?.filter((s) => !s.current).length ?? 0;
  return (
    <Card>
      <CardHeader>
        <CardTitle>Where you're signed in</CardTitle>
        <CardDescription>Browsers and phones with a session on this account.</CardDescription>
      </CardHeader>
      <CardContent className="grid gap-3">
        {sessions.isPending ? (
          <Skeleton className="h-32" />
        ) : sessions.error ? (
          <Alert variant="destructive">
            <AlertDescription>{sessions.error.message}</AlertDescription>
          </Alert>
        ) : (
          <ConnectedList aria-label="Sessions">
            {sessions.data?.map((s: Schemas["AccountSession"]) => (
              <ConnectedRow
                key={s.id}
                leading={
                  <div className="flex size-9 items-center justify-center rounded-xl bg-muted">
                    {s.kind === "mobile" ? (
                      <Smartphone className="size-4" />
                    ) : (
                      <Laptop className="size-4" />
                    )}
                  </div>
                }
                title={
                  <span className="flex items-center gap-2">
                    {describeAgent(s.user_agent)}
                    {s.current && <Badge variant="success">This one</Badge>}
                  </span>
                }
                description={`${s.host || s.scope} · ${s.ip || "unknown address"} · active ${formatRelative(s.last_seen_at)}`}
                trailing={
                  !s.current && (
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => revoke.mutate(s.id)}
                      disabled={revoke.isPending}
                    >
                      Sign out
                    </Button>
                  )
                }
              />
            ))}
          </ConnectedList>
        )}
        {others > 0 && (
          <div>
            <Button variant="outline" onClick={() => setConfirmAll(true)}>
              <LogOut /> Sign out everywhere else
            </Button>
          </div>
        )}
      </CardContent>
      <ConfirmDialog
        open={confirmAll}
        onOpenChange={setConfirmAll}
        title="Sign out everywhere else?"
        description={`${others} other ${others === 1 ? "session ends" : "sessions end"}. This one stays signed in.`}
        confirmLabel="Sign out others"
        pending={revokeOthers.isPending}
        onConfirm={() => revokeOthers.mutate()}
      />
    </Card>
  );
}

/** Account security: profile, password, two-step sign-in and sessions. */
export function SecurityPage() {
  return (
    <>
      <PageHeader title="Security" description="Your account, wherever you sign in to NEXIQ." />
      <div className="grid gap-6">
        <Profile />
        <TwoStep />
        <PasswordCard />
        <Sessions />
        <YourData />
      </div>
    </>
  );
}
