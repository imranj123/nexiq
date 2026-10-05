import type { Billing, BillingPlan, Invoice } from "@/lib/api";

/**
 * Billing: the organization's plan, where it stands, what it uses, and, for
 * owners on a platform the app may sell on, the plans to buy. The route
 * (`app/(app)/billing.tsx`) owns loading and the purchase; each platform
 * draws it (`billing-view.android.tsx`, `ios/billing-view.tsx`, and
 * `billing-view.tsx` for the web).
 */
export interface BillingViewProps {
  billing?: Billing;
  invoices: Invoice[];
  /** Owners buy and manage; admins see. */
  owner: boolean;
  /** This phone may start a purchase (canBuyHere). */
  canBuy: boolean;
  /** The plan being bought, or "portal", while its browser is open or its result awaited. */
  busy?: string;
  onBuy: (plan: BillingPlan) => void;
  onManage: () => void;
  onOpenInvoice: (invoice: Invoice) => void;
  onBack: () => void;
  /** A transient error, or what a purchase did ("Your trial has started."). */
  message: string;
  onDismissMessage: () => void;
  onRetry: () => void;
  refreshing: boolean;
  onRefresh: () => void;
  /** A terminal error: nothing could be loaded. */
  failed?: string;
}
