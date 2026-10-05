import type { Billing, BillingPlan, Invoice } from "@/lib/api";

/**
 * Billing: the organization's current plan, where it stands, what it uses,
 * and its invoices. Owners pay here (add the card, pay what's due, manage the
 * card) where the platform allows; the plan itself is changed in the org
 * console on the web. The route (`app/(app)/billing.tsx`) owns loading and
 * payments; each platform draws it (`billing-view.android.tsx`,
 * `ios/billing-view.tsx`, and `billing-view.tsx` for the web).
 */
export interface BillingViewProps {
  billing?: Billing;
  invoices: Invoice[];
  /** Owners pay; admins see. */
  owner: boolean;
  /** The org console's billing page, where the plan is changed; undefined when unknown. */
  consoleURL?: string;
  /** This phone may take a payment (canPayHere); otherwise payments are on the web. */
  canPay: boolean;
  /** "card", "portal" or an invoice id, while its page is open or its result awaited. */
  busy?: string;
  /** Adds the card and starts the current plan's trial (an organization still pending). */
  onAddCard: () => void;
  /** Pays what is due and manages the card, in the provider's portal. */
  onManagePayment: () => void;
  /** Pays one open invoice on the provider's page. */
  onPayInvoice: (invoice: Invoice) => void;
  /** Opens a paid invoice to read or download. */
  onOpenInvoice: (invoice: Invoice) => void;
  /** The org console's billing page in the browser: where the plan is changed. */
  onOpenConsole: () => void;
  /** The full bill history. */
  onOpenHistory: () => void;
  onBack: () => void;
  /** A transient error, or what a payment did ("Your trial has started."). */
  message: string;
  onDismissMessage: () => void;
  onRetry: () => void;
  refreshing: boolean;
  onRefresh: () => void;
  /** A terminal error: nothing could be loaded. */
  failed?: string;
}

/** Bill history: every invoice, newest first, each to read or pay. */
export interface BillingHistoryViewProps {
  invoices?: Invoice[];
  /** Owners pay open invoices where the platform allows. */
  canPay: boolean;
  busy?: string;
  onPayInvoice: (invoice: Invoice) => void;
  onOpenInvoice: (invoice: Invoice) => void;
  onBack: () => void;
  message: string;
  onDismissMessage: () => void;
  onRetry: () => void;
  refreshing: boolean;
  onRefresh: () => void;
  failed?: string;
}
