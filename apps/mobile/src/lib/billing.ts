/** What an organization's billing state looks like to the app. */
export interface BillingState {
  dunning: string;
  status: string;
  trial_ends_at?: string;
  locks_at?: string;
}

const DAY = 24 * 60 * 60 * 1000;

/**
 * The line the fleet shows when payment is late or the trial is ending, or
 * undefined. Screens keep playing in every case; the app says so.
 */
export function billingNotice(billing: BillingState | undefined, now = Date.now()): string | undefined {
  if (!billing) return undefined;
  switch (billing.dunning) {
    case "overdue": {
      const day = billing.locks_at ? new Date(billing.locks_at).toLocaleDateString() : "soon";
      return `Payment is overdue. Editing pauses on ${day}; screens keep playing.`;
    }
    case "locked":
      return "Payment is late, so editing is paused. Screens keep playing. An owner can settle it in Billing on the web.";
    case "frozen":
      return "Payment is late, so changes are paused. Screens keep playing. An owner can settle it in Billing on the web.";
  }
  if (billing.status === "trialing" && billing.trial_ends_at) {
    const left = Math.ceil((new Date(billing.trial_ends_at).getTime() - now) / DAY);
    if (left <= 0) return "The trial has ended. Subscribe in Billing on the web to keep editing.";
    if (left <= 3) return `The trial ends in ${left} day${left === 1 ? "" : "s"}. Subscribe in Billing on the web.`;
  }
  return undefined;
}
