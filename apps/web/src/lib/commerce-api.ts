import "server-only";

import { cookies, headers } from "next/headers";

export interface CommerceCartCourse {
  public_id: string;
  slug: string;
  title: string;
  thumbnail?: string;
  teacher: string;
  course_path: string;
}

export interface CommerceCartProduct {
  public_id: string;
  slug: string;
  title: string;
  thumbnail?: string;
  seller: string;
  product_type: "virtual" | "physical";
  product_path: string;
}

export interface CommerceCartBundle {
  public_id: string;
  slug: string;
  title: string;
  thumbnail?: string;
  teacher: string;
  course_count: number;
  bundle_path: string;
}

export interface CommerceCartEventTicket {
  public_id: string;
  event_id: string;
  event_slug: string;
  title: string;
  event_title: string;
  thumbnail?: string;
  organizer: string;
  event_path: string;
}

export interface CommerceCartMeetingPackage {
  public_id: string;
  title: string;
  icon?: string;
  creator: string;
  session_count: number;
  session_duration_minutes: number;
  package_path: string;
}

export interface CommerceCartMeetingBooking {
  public_id: string;
  instructor: string;
  instructor_username?: string;
  instructor_avatar?: string;
  booking_date: string;
  time_label: string;
  meeting_type: "online" | "in_person";
  participant_count: number;
  duration_minutes: number;
  meeting_path: string;
}

export type CommerceItemKind = "course" | "product" | "bundle" | "event_ticket" | "meeting_package" | "meeting_booking";

export interface CommerceCartItem {
  public_id: string;
  kind: CommerceItemKind;
  course?: CommerceCartCourse;
  product?: CommerceCartProduct;
  bundle?: CommerceCartBundle;
  event_ticket?: CommerceCartEventTicket;
  meeting_package?: CommerceCartMeetingPackage;
  meeting_booking?: CommerceCartMeetingBooking;
  quantity: number;
  unit_price_minor: number;
  total_minor: number;
  currency: string;
  added_at: string;
  available: boolean;
}

export interface CommerceCart {
  items: CommerceCartItem[];
  totals: Array<{ kind: CommerceItemKind; currency: string; subtotal_minor: number }>;
  item_count: number;
}

export interface CommerceOrderItem {
  public_id: string;
  kind: CommerceItemKind;
  course_public_id?: string;
  course_slug?: string;
  product_public_id?: string;
  product_slug?: string;
  product_type?: "virtual" | "physical";
  bundle_public_id?: string;
  bundle_slug?: string;
  event_ticket_id?: string;
  event_id?: string;
  event_slug?: string;
  meeting_package_id?: string;
  meeting_booking_id?: string;
  title: string;
  quantity: number;
  unit_price_minor: number;
  subtotal_minor: number;
  discount_minor: number;
  tax_minor: number;
  tax_country?: string;
  tax_name?: string;
  tax_rate_basis_points: number;
  tax_base_minor: number;
  shipping_minor: number;
  total_minor: number;
}

export interface CommercePaymentMethod {
  provider: string;
  account_id: string;
  label: string;
  instructions?: string;
  logo?: string;
  currency?: string;
  account_details: Record<string, string>;
}

export interface OfflinePaymentRequest {
  public_id: string;
  order_id: string;
  order_reference: string;
  payer_id: string;
  payer_name: string;
  payment_account_id: string;
  payment_account: string;
  reference_number: string;
  paid_at: string;
  status: "submitted" | "approved" | "rejected" | "refunded";
  amount_minor: number;
  currency: string;
  attachment_ready: boolean;
  rejection_reason?: string;
  submitted_at: string;
  reviewed_at?: string;
  contains_products: boolean;
  contains_physical_products: boolean;
}

export interface OfflinePaymentAccount {
  public_id: string;
  title: string;
  instructions?: string;
  logo?: string;
  currency?: string;
  account_details: Record<string, string>;
  status: "active" | "inactive";
}

export interface CommerceOrder {
  public_id: string;
  reference: string;
  status: "pending_payment" | "processing" | "paid" | "failed" | "cancelled" | "expired" | "refunded";
  currency: string;
  subtotal_minor: number;
  discount_minor: number;
  tax_minor: number;
  tax_country?: string;
  tax_evidence_source?: "customer_declared" | "shipping_address";
  shipping_minor: number;
  total_minor: number;
  coupon_code?: string;
  expires_at: string;
  created_at: string;
  items: CommerceOrderItem[];
  payment_methods: CommercePaymentMethod[];
  offline_payment?: OfflinePaymentRequest;
  can_pay: boolean;
  shipping_address_configured: boolean;
  checkout_path: string;
}

export interface OnlinePaymentAvailability {
  enabled: boolean;
  provider?: string;
}

export interface CommerceCouponPreview {
  public_id: string;
  code: string;
  title: string;
  currency: string;
  subtotal_minor: number;
  discount_minor: number;
  total_minor: number;
  eligible_item_count: number;
  expires_at: string;
}

export interface CommerceDiscountCodeAdmin {
  public_id: string;
  title: string;
  code: string;
  status: "active" | "inactive";
  discount_type: "percentage" | "fixed_amount";
  source: "all" | "course";
  user_scope: "all_users" | "special_users";
  currency: string;
  percent?: number;
  amount_minor?: number;
  max_amount_minor?: number;
  minimum_order_minor: number;
  usage_limit: number;
  used_count: number;
  reserved_count: number;
  first_purchase_only: boolean;
  private: boolean;
  course_ids: string[];
  account_ids: string[];
  starts_at: string;
  expires_at: string;
  created_at: string;
}

export interface CommercePurchase {
  public_id: string;
  order_id?: string;
  order_reference?: string;
  tax_document_ready: boolean;
  status: "active" | "refunded";
  currency: string;
  amount_minor: number;
  discount_minor: number;
  tax_minor: number;
  shipping_minor: number;
  total_minor: number;
  seller_name: string;
  item_kind: CommerceItemKind;
  course_id: string;
  course_slug: string;
  course_title: string;
  product_id?: string;
  product_slug?: string;
  product_title?: string;
  product_type?: "virtual" | "physical";
  bundle_id?: string;
  bundle_slug?: string;
  bundle_title?: string;
  event_ticket_id?: string;
  event_ticket_title?: string;
  event_id?: string;
  event_slug?: string;
  event_title?: string;
  meeting_package_id?: string;
  meeting_package_title?: string;
  meeting_booking_id?: string;
  meeting_booking_title?: string;
  fulfillment_status?: "available" | "pending" | "processing" | "shipped" | "delivered" | "refunded" | "cancelled";
  payment_method: string;
  sold_at: string;
  refunded_at?: string;
}

export interface CommerceShippingAddress {
  recipient: string;
  phone: string;
  address_line_1: string;
  address_line_2?: string;
  city: string;
  region?: string;
  postal_code?: string;
  country_code: string;
}

export interface CommerceProductFulfillment {
  public_id: string;
  order_id: string;
  order_reference: string;
  product_id: string;
  product_slug: string;
  product_title: string;
  buyer_name: string;
  status: "pending" | "processing" | "shipped" | "delivered";
  quantity: number;
  shipping_address: CommerceShippingAddress;
  created_at: string;
  updated_at: string;
  shipped_at?: string;
  delivered_at?: string;
}

export interface CommerceLedgerEntry {
  public_id: string;
  purpose: string;
  owner_name?: string;
  side: "debit" | "credit";
  amount_minor: number;
  memo?: string;
}

export interface CommerceFinancialTransaction {
  public_id: string;
  source_type: string;
  source_id: string;
  order_reference?: string;
  event_type: "payment_captured" | "refund_completed" | "payout_completed";
  status: "posted";
  currency: string;
  amount_minor: number;
  effective_at: string;
  posted_at: string;
  reversal_of?: string;
  entries: CommerceLedgerEntry[];
}

export interface CommercePaymentReconciliationLine {
  public_id: string;
  provider_reference: string;
  source: "statement" | "internal";
  result: "matched" | "missing_internal" | "missing_provider" | "amount_mismatch" | "status_mismatch" | "currency_mismatch";
  statement_status?: "captured" | "refunded" | "failed" | "cancelled";
  internal_status?: "captured" | "refunded" | "failed" | "cancelled";
  statement_amount_minor?: number;
  internal_amount_minor?: number;
  currency: string;
  payment_attempt_id?: string;
  order_id?: string;
}

export interface CommercePaymentReconciliation {
  public_id: string;
  provider: string;
  statement_reference: string;
  period_start: string;
  period_end: string;
  currency: string;
  status: "balanced" | "review_required";
  statement_count: number;
  internal_count: number;
  matched_count: number;
  discrepancy_count: number;
  statement_total_minor: number;
  internal_total_minor: number;
  created_at: string;
  lines?: CommercePaymentReconciliationLine[];
}

export interface CommercePayout {
  public_id: string;
  seller_id: string;
  seller_name: string;
  status: "requested" | "completed" | "rejected";
  currency: string;
  amount_minor: number;
  destination_label: string;
  provider?: string;
  provider_reference_last4?: string;
  rejection_reason?: string;
  requested_at: string;
  reviewed_at?: string;
  completed_at?: string;
  rejected_at?: string;
  transaction_id?: string;
}

export interface CommercePayoutSummary {
  currency: string;
  ledger_balance_minor: number;
  pending_minor: number;
  available_minor: number;
  completed_minor: number;
}

export interface CommerceTaxRule {
  public_id: string;
  country_code: string;
  tax_class: "course" | "bundle" | "event_ticket" | "meeting_package" | "meeting_booking" | "digital_product" | "physical_product";
  name: string;
  rate_basis_points: number;
  status: "active" | "inactive";
  valid_from: string;
  valid_until?: string;
  created_at: string;
}

export interface CommerceTaxDocumentLine {
  public_id: string;
  description: string;
  quantity: number;
  subtotal_minor: number;
  discount_minor: number;
  tax_base_minor: number;
  tax_minor: number;
  shipping_minor: number;
  total_minor: number;
  tax_name?: string;
  rate_basis_points: number;
}

export interface CommerceTaxDocument {
  public_id: string;
  document_number: string;
  document_type: "receipt" | "credit_note";
  order_id: string;
  order_reference: string;
  status: "issued" | "void";
  currency: string;
  subtotal_minor: number;
  discount_minor: number;
  tax_minor: number;
  shipping_minor: number;
  total_minor: number;
  tax_country?: string;
  issuer: Record<string, string>;
  buyer: Record<string, string>;
  content_sha256: string;
  issued_at: string;
  lines: CommerceTaxDocumentLine[];
}

export interface CommerceTaxSummary {
  currency: string;
  period_start: string;
  period_end: string;
  receipt_count: number;
  credit_count: number;
  net_subtotal_minor: number;
  net_tax_minor: number;
  net_total_minor: number;
}

export interface CommerceEventPass {
  public_id: string;
  code: string;
  status: "active" | "refunded" | "cancelled";
  ticket_title: string;
  event_id: string;
  event_slug: string;
  event_title: string;
  event_type: "online" | "in_person";
  thumbnail?: string;
  location?: string;
  timezone: string;
  starts_at?: string;
  ends_at?: string;
  paid_amount_minor: number;
  currency: string;
  paid_at: string;
  checked_in: boolean;
  checked_in_at?: string;
  qr_value: string;
  event_path: string;
}

export interface CommerceEventAttendee {
  ticket_public_id: string;
  code: string;
  status: "active" | "refunded" | "cancelled";
  buyer_name: string;
  ticket_title: string;
  paid_at: string;
  checked_in: boolean;
  checked_in_at?: string;
}

interface Envelope<T> { success: boolean; data?: T; error?: { code?: string; message?: string }; meta?: { pagination?: { current_page: number; last_page: number; per_page: number; total: number }; event?: { public_id: string; slug: string; title: string } }; }

export class CommerceSessionError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

const apiBaseURL = process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081";

export async function getCommerceCart() {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const response = await fetch(`${apiBaseURL}/api/v3/me/cart?locale=fr`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as Envelope<CommerceCart>;
  if (!response.ok || !payload.success || !payload.data) throw new CommerceSessionError(response.status, payload.error?.message ?? "Cart unavailable");
  return payload.data;
}

export async function getCommerceOrder(identifier: string) {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const response = await fetch(`${apiBaseURL}/api/v3/me/orders/${encodeURIComponent(identifier)}?locale=fr`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as Envelope<CommerceOrder>;
  if (!response.ok || !payload.success || !payload.data) throw new CommerceSessionError(response.status, payload.error?.message ?? "Order unavailable");
  return payload.data;
}

export async function getOnlinePaymentAvailability(): Promise<OnlinePaymentAvailability> {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  try {
    const response = await fetch(`${apiBaseURL}/api/v3/me/payments/online`, {
      headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
      cache: "no-store",
      signal: AbortSignal.timeout(10_000),
    });
    const payload = await response.json() as Envelope<OnlinePaymentAvailability>;
    if (!response.ok || !payload.success || !payload.data) return { enabled: false };
    return payload.data;
  } catch {
    return { enabled: false };
  }
}

export async function getOfflinePaymentAdministration(filters: { status: string; search: string; page: number }) {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const forwarded = { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" };
  const query = new URLSearchParams({ status: filters.status, search: filters.search, page: String(filters.page), locale: "fr" });
  const [accountsResponse, paymentsResponse] = await Promise.all([
    fetch(`${apiBaseURL}/api/v3/admin/offline-payment-accounts?locale=fr`, { headers: forwarded, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
    fetch(`${apiBaseURL}/api/v3/admin/offline-payments?${query}`, { headers: forwarded, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
  ]);
  const accountsPayload = await accountsResponse.json() as Envelope<OfflinePaymentAccount[]>;
  const paymentsPayload = await paymentsResponse.json() as Envelope<OfflinePaymentRequest[]>;
  const failed = !accountsResponse.ok || !accountsPayload.success ? { response: accountsResponse, payload: accountsPayload } : !paymentsResponse.ok || !paymentsPayload.success ? { response: paymentsResponse, payload: paymentsPayload } : null;
  if (failed) throw new CommerceSessionError(failed.response.status, failed.payload.error?.message ?? "Offline payment administration unavailable");
  return {
    accounts: accountsPayload.data ?? [],
    payments: paymentsPayload.data ?? [],
    pagination: paymentsPayload.meta?.pagination ?? { current_page: 1, last_page: 1, per_page: 20, total: 0 },
  };
}

export async function getCommercePurchases(filters: { status: string; page: number }) {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({ status: filters.status, page: String(filters.page), locale: "fr" });
  const response = await fetch(`${apiBaseURL}/api/v3/me/purchases?${query}`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as Envelope<CommercePurchase[]>;
  if (!response.ok || !payload.success) throw new CommerceSessionError(response.status, payload.error?.message ?? "Purchase history unavailable");
  return { items: payload.data ?? [], pagination: payload.meta?.pagination ?? { current_page: 1, last_page: 1, per_page: 12, total: 0 } };
}

export async function getEventPasses(filters: { status: string; page: number }) {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({ status: filters.status, page: String(filters.page), locale: "fr" });
  const response = await fetch(`${apiBaseURL}/api/v3/me/event-tickets?${query}`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" }, cache: "no-store", signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as Envelope<CommerceEventPass[]>;
  if (!response.ok || !payload.success) throw new CommerceSessionError(response.status, payload.error?.message ?? "Event pass wallet unavailable");
  return { items: payload.data ?? [], pagination: payload.meta?.pagination ?? { current_page: 1, last_page: 1, per_page: 12, total: 0 } };
}

export async function getEventAttendees(eventIdentifier: string, filters: { status: string; search: string; page: number }) {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({ status: filters.status, search: filters.search, page: String(filters.page), locale: "fr" });
  const response = await fetch(`${apiBaseURL}/api/v3/me/events/${encodeURIComponent(eventIdentifier)}/attendees?${query}`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" }, cache: "no-store", signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as Envelope<CommerceEventAttendee[]>;
  if (!response.ok || !payload.success) throw new CommerceSessionError(response.status, payload.error?.message ?? "Event attendee list unavailable");
  return { event: payload.meta?.event ?? { public_id: eventIdentifier, slug: eventIdentifier, title: "Contrôle des entrées" }, items: payload.data ?? [], pagination: payload.meta?.pagination ?? { current_page: 1, last_page: 1, per_page: 30, total: 0 } };
}

export async function getProductFulfillments(filters: { status: string; page: number }) {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({ status: filters.status, page: String(filters.page), locale: "fr" });
  const response = await fetch(`${apiBaseURL}/api/v3/me/product-fulfillments?${query}`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as Envelope<CommerceProductFulfillment[]>;
  if (!response.ok || !payload.success) throw new CommerceSessionError(response.status, payload.error?.message ?? "Product fulfillment queue unavailable");
  return { items: payload.data ?? [], pagination: payload.meta?.pagination ?? { current_page: 1, last_page: 1, per_page: 20, total: 0 } };
}

export async function getFinancialJournal(filters: { currency: string; eventType: string; search: string; page: number }) {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({ currency: filters.currency, event_type: filters.eventType, search: filters.search, page: String(filters.page) });
  const response = await fetch(`${apiBaseURL}/api/v3/admin/financial/transactions?${query}`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as Envelope<CommerceFinancialTransaction[]>;
  if (!response.ok || !payload.success) throw new CommerceSessionError(response.status, payload.error?.message ?? "Financial journal unavailable");
  return { items: payload.data ?? [], pagination: payload.meta?.pagination ?? { current_page: 1, last_page: 1, per_page: 20, total: 0 } };
}

export async function getPaymentReconciliations(filters: { provider: string; status: string; page: number }) {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({ provider: filters.provider, status: filters.status, page: String(filters.page) });
  const response = await fetch(`${apiBaseURL}/api/v3/admin/payment-reconciliations?${query}`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as Envelope<CommercePaymentReconciliation[]>;
  if (!response.ok || !payload.success) throw new CommerceSessionError(response.status, payload.error?.message ?? "Payment reconciliations unavailable");
  return { items: payload.data ?? [], pagination: payload.meta?.pagination ?? { current_page: 1, last_page: 1, per_page: 20, total: 0 } };
}

export async function getSellerPayouts(filters: { status: string; currency: string; page: number }) {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const forwarded = { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" };
  const query = new URLSearchParams({ status: filters.status, currency: filters.currency, page: String(filters.page) });
  const [summaryResponse, payoutsResponse] = await Promise.all([
    fetch(`${apiBaseURL}/api/v3/me/payouts/summary?${new URLSearchParams({ currency: filters.currency })}`, { headers: forwarded, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
    fetch(`${apiBaseURL}/api/v3/me/payouts?${query}`, { headers: forwarded, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
  ]);
  const summaryPayload = await summaryResponse.json() as Envelope<CommercePayoutSummary>;
  const payoutsPayload = await payoutsResponse.json() as Envelope<CommercePayout[]>;
  const failed = !summaryResponse.ok || !summaryPayload.success ? { response: summaryResponse, payload: summaryPayload } : !payoutsResponse.ok || !payoutsPayload.success ? { response: payoutsResponse, payload: payoutsPayload } : null;
  if (failed) throw new CommerceSessionError(failed.response.status, failed.payload.error?.message ?? "Seller payouts unavailable");
  return {
    summary: summaryPayload.data ?? { currency: filters.currency, ledger_balance_minor: 0, pending_minor: 0, available_minor: 0, completed_minor: 0 },
    items: payoutsPayload.data ?? [],
    pagination: payoutsPayload.meta?.pagination ?? { current_page: 1, last_page: 1, per_page: 20, total: 0 },
  };
}

export async function getPayoutAdministration(filters: { status: string; currency: string; search: string; page: number }) {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({ status: filters.status, currency: filters.currency, search: filters.search, page: String(filters.page) });
  const response = await fetch(`${apiBaseURL}/api/v3/admin/payouts?${query}`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as Envelope<CommercePayout[]>;
  if (!response.ok || !payload.success) throw new CommerceSessionError(response.status, payload.error?.message ?? "Payout administration unavailable");
  return { items: payload.data ?? [], pagination: payload.meta?.pagination ?? { current_page: 1, last_page: 1, per_page: 20, total: 0 } };
}

export async function getDiscountCodeAdministration(filters: { status: string; search: string; page: number }) {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const query = new URLSearchParams({ status: filters.status, search: filters.search, page: String(filters.page) });
  const response = await fetch(`${apiBaseURL}/api/v3/admin/discount-codes?${query}`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as Envelope<CommerceDiscountCodeAdmin[]>;
  if (!response.ok || !payload.success) throw new CommerceSessionError(response.status, payload.error?.message ?? "Discount code administration unavailable");
  return { items: payload.data ?? [], pagination: payload.meta?.pagination ?? { current_page: 1, last_page: 1, per_page: 20, total: 0 } };
}

export async function getTaxAdministration(filters: { country: string; taxClass: string; status: string; currency: string; start: string; end: string; page: number }) {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const forwarded = { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" };
  const ruleQuery = new URLSearchParams({ country: filters.country, tax_class: filters.taxClass, status: filters.status, page: String(filters.page) });
  const summaryQuery = new URLSearchParams({ currency: filters.currency, start: filters.start, end: filters.end });
  const [rulesResponse, summaryResponse] = await Promise.all([
    fetch(`${apiBaseURL}/api/v3/admin/tax-rules?${ruleQuery}`, { headers: forwarded, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
    fetch(`${apiBaseURL}/api/v3/admin/tax-summary?${summaryQuery}`, { headers: forwarded, cache: "no-store", signal: AbortSignal.timeout(10_000) }),
  ]);
  const rulesPayload = await rulesResponse.json() as Envelope<CommerceTaxRule[]>;
  const summaryPayload = await summaryResponse.json() as Envelope<CommerceTaxSummary>;
  const failed = !rulesResponse.ok || !rulesPayload.success ? { response: rulesResponse, payload: rulesPayload } : !summaryResponse.ok || !summaryPayload.success ? { response: summaryResponse, payload: summaryPayload } : null;
  if (failed) throw new CommerceSessionError(failed.response.status, failed.payload.error?.message ?? "Tax administration unavailable");
  return {
    rules: rulesPayload.data ?? [],
    pagination: rulesPayload.meta?.pagination ?? { current_page: 1, last_page: 1, per_page: 20, total: 0 },
    summary: summaryPayload.data ?? { currency: filters.currency, period_start: filters.start, period_end: filters.end, receipt_count: 0, credit_count: 0, net_subtotal_minor: 0, net_tax_minor: 0, net_total_minor: 0 },
  };
}

export async function getOrderTaxDocuments(identifier: string) {
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const response = await fetch(`${apiBaseURL}/api/v3/me/orders/${encodeURIComponent(identifier)}/tax-documents`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as Envelope<CommerceTaxDocument[]>;
  if (!response.ok || !payload.success || !payload.data) throw new CommerceSessionError(response.status, payload.error?.message ?? "Transaction receipt unavailable");
  return payload.data;
}
