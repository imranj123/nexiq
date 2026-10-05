import { useCallback, useEffect, useRef, useState } from "react";
import { listMyOrgs, type AccountOrg } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { M3Button, M3Empty, M3Row, M3Screen, M3Skeleton } from "@/components/m3";

/**
 * Picks the organization the phone acts in: after signing in (where a single
 * membership is opened straight away) and from More, to switch.
 */
export function OrgPicker({
  onBack,
  onChosen,
  autoOpenSingle,
}: {
  onBack?: () => void;
  onChosen?: () => void;
  autoOpenSingle?: boolean;
}) {
  const { session, chooseOrg, signOut } = useAuth();
  const [orgs, setOrgs] = useState<AccountOrg[] | null>(null);
  const [loadError, setLoadError] = useState("");
  const [error, setError] = useState("");
  const [opening, setOpening] = useState("");
  const autoOpened = useRef(false);
  const current = session?.org?.slug;

  const open = useCallback(
    async (slug: string) => {
      setError("");
      setOpening(slug);
      try {
        await chooseOrg(slug);
        onChosen?.();
      } catch (err) {
        setError(err instanceof Error ? err.message : "Couldn't open the organization");
      } finally {
        setOpening("");
      }
    },
    [chooseOrg, onChosen],
  );

  const load = useCallback(async () => {
    setLoadError("");
    try {
      const list = await listMyOrgs();
      setOrgs(list);
      if (autoOpenSingle && list.length === 1 && !autoOpened.current) {
        autoOpened.current = true;
        await open(list[0].org.slug);
      }
    } catch (err) {
      setLoadError(err instanceof Error ? err.message : "Couldn't load your organizations");
    }
  }, [autoOpenSingle, open]);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <M3Screen
      title="Organizations"
      subtitle={session?.user.email}
      onBack={onBack}
      busy={!!opening}
      snackbar={
        loadError
          ? { message: loadError, actionLabel: "Retry", onAction: () => void load(), onDismiss: () => setLoadError("") }
          : { message: error, onDismiss: () => setError("") }
      }
    >
      {loadError && !orgs ? (
        <M3Empty
          icon={require("@/assets/icons/wifi_off.xml")}
          title="Can’t load your organizations"
          body="NEXIQ didn’t answer. Check your connection and try again."
        />
      ) : null}
      {!orgs && !loadError ? <M3Skeleton variant="rows" count={3} /> : null}
      {orgs?.length === 0 ? (
        <M3Empty
          title="No organizations yet"
          body="This account doesn't belong to an organization. Ask an owner to invite you."
        />
      ) : null}
      {orgs?.map(({ org, role }, index) => (
        <M3Row
          key={org.id}
          index={index}
          count={orgs.length}
          title={org.name}
          meta={org.slug === current ? "Current" : undefined}
          caption={org.status === "suspended" ? `${role} · suspended` : role}
          onPress={opening ? undefined : () => void open(org.slug)}
        />
      ))}
      {!onBack ? (
        <M3Button title="Sign out" variant="outlined" onPress={() => void signOut()} />
      ) : null}
    </M3Screen>
  );
}
