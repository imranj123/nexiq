import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Download, Trash2 } from "lucide-react";
import { useState } from "react";
import { client, unwrap } from "@/api/client";
import { Alert, AlertDescription } from "@/components/ui/alert";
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
import { meKey, useMe } from "@/lib/session";

/** Downloading the account's data, and deleting the account. */
export function YourData() {
  const { data: me } = useMe();
  const [deleting, setDeleting] = useState(false);
  const download = useMutation({
    mutationFn: () => unwrap(client.GET("/v1/account/export")),
    onSuccess: (data) => {
      const url = URL.createObjectURL(
        new Blob([JSON.stringify(data, null, 2)], { type: "application/json" }),
      );
      const a = document.createElement("a");
      a.href = url;
      a.download = `nexiq-account-${new Date().toISOString().slice(0, 10)}.json`;
      a.click();
      URL.revokeObjectURL(url);
    },
  });
  if (!me || me.scope === "platform") return null;
  return (
    <Card>
      <CardHeader>
        <CardTitle>Your data</CardTitle>
        <CardDescription>
          A copy of what NEXIQ holds about your account, or deleting the account for good.
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-wrap gap-3">
        <Button variant="outline" onClick={() => download.mutate()} disabled={download.isPending}>
          <Download /> Download my data
        </Button>
        <Button variant="destructive" onClick={() => setDeleting(true)}>
          <Trash2 /> Delete account
        </Button>
      </CardContent>
      <DeleteAccountDialog
        open={deleting}
        onOpenChange={setDeleting}
        needsCode={!!me.mfa_enabled}
      />
    </Card>
  );
}

function DeleteAccountDialog({
  open,
  onOpenChange,
  needsCode,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  needsCode: boolean;
}) {
  const qc = useQueryClient();
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const remove = useMutation({
    mutationFn: () =>
      unwrap(
        client.POST("/v1/account/delete", {
          body: { password, code: needsCode ? code.trim() : undefined },
        }),
      ),
    meta: { silent: true },
    onSuccess: () => {
      // The session went with the account.
      qc.clear();
      qc.setQueryData(meKey, null);
    },
  });
  const error =
    remove.error instanceof Error
      ? remove.error.message
      : remove.error
        ? "Couldn't delete the account."
        : "";
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            remove.mutate();
          }}
          className="grid gap-4"
        >
          <DialogHeader>
            <DialogTitle>Delete your account?</DialogTitle>
            <DialogDescription>
              Your sign-in, second factor and memberships are deleted at once, for good. An
              organization only you belong to is deleted too, and its subscription ends with the
              period you've paid for. If you're the only owner of an organization others use, make
              someone else an owner first.
            </DialogDescription>
          </DialogHeader>
          {error && (
            <Alert variant="destructive">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}
          <div className="grid gap-1.5">
            <Label htmlFor="delete-password">Password</Label>
            <Input
              id="delete-password"
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </div>
          {needsCode && (
            <div className="grid gap-1.5">
              <Label htmlFor="delete-code">Authenticator code</Label>
              <Input
                id="delete-code"
                inputMode="numeric"
                autoComplete="one-time-code"
                value={code}
                onChange={(e) => setCode(e.target.value)}
              />
            </div>
          )}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button
              type="submit"
              variant="destructive"
              disabled={!password || (needsCode && code.trim().length < 6) || remove.isPending}
            >
              Delete account
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
