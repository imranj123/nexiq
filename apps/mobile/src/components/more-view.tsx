import { M3Button, M3PickerRow, M3Row, M3Screen, M3Section } from "@/components/m3";
import { OPERATOR_LINKS, type MoreViewProps } from "./more-view-types";

/**
 * More for Android (and web): Material grouped rows. iOS draws its own, in
 * `ios/more-view.tsx`.
 */
export function MoreView({
  account,
  org,
  about,
  onDeleteAccount,
  appearance,
  onPickAppearance,
  billing,
  sheet,
  onOpen,
  signingOut,
  onSignOut,
  error,
  onRetry,
  onDismissError,
  refreshing,
  onRefresh,
}: MoreViewProps) {
  const accountRows = [
    { title: account.email, meta: account.name },
    ...(account.role ? [{ title: "Role", meta: account.role }] : []),
  ];

  return (
    <M3Screen
      title="More"
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message: error, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissError }}
      sheet={sheet}
    >
      <M3Section label="Operator" />
      {OPERATOR_LINKS.map((link, index) => (
        <M3Row
          key={link.href}
          index={index}
          count={OPERATOR_LINKS.length}
          title={link.title}
          meta={link.meta}
          onPress={() => onOpen(link.href)}
        />
      ))}

      <M3Section label="Appearance" />
      <M3PickerRow label="Theme" value={appearance} placeholder="Follow the phone" onPress={onPickAppearance} />

      <M3Section label="Account" />
      {accountRows.map((row, index) => (
        <M3Row key={row.title} index={index} count={accountRows.length} title={row.title} meta={row.meta} />
      ))}

      <M3Section label="Organization" />
      <M3Row
        index={0}
        count={org.workspaces.length + 1}
        title={org.name}
        meta={org.workspaces.length ? undefined : "No workspaces"}
      />
      {org.workspaces.map((ws, index) => (
        <M3Row key={ws.id} index={index + 1} count={org.workspaces.length + 1} title={ws.name} />
      ))}

      {billing ? (
        <>
          <M3Section label="Billing" />
          <M3Row index={0} count={1} title="Billing" meta={billing.caption} onPress={billing.onOpen} />
        </>
      ) : null}
      <M3Section label="About" />
      <M3Row index={0} count={1} title="NEXIQ" meta={about} />

      <M3Button title="Sign out" variant="outlined" onPress={onSignOut} loading={signingOut} />
      <M3Button title="Delete account" variant="error" onPress={onDeleteAccount} />
    </M3Screen>
  );
}
