// Mirrors the JSON of the Go API. Every amount is exact text, never a number.
export type Money = string;

export interface Me { id: string; name: string; email: string; phone: string; role: string; role_key: string; permissions: string[] }
export interface Session { access_token: string; refresh_token: string; user: Me }
export interface List<T> { data: T[]; total: number; sum?: Money }
export interface Named { id: string; name: string }

export interface Category extends Named { is_active: boolean }
export interface ExpenseCategory extends Category { scope: 'event' | 'business' | 'both'; report_group: string }
export interface Lookups {
  item_categories: Category[]; units: Category[]; expense_categories: ExpenseCategory[];
  payment_methods: string[]; today: string; business_name: string;
  invoice_layout?: Layout;
  gst?: { enabled: boolean; rate: string; inclusive: boolean; state: string; states: { code: string; name: string }[] };
}
export interface Customer extends Named { phone: string; email: string; address: string; notes: string; tax_id: string }
export interface EventGST { enabled: boolean; rate: string; inclusive: boolean; state: string }
export interface Tax { taxable: Money; cgst: Money; sgst: Money; igst: Money; gst: Money }
export interface CustomerDetail extends Customer { events: EventView[]; total_billed?: Money; outstanding?: Money; payments?: Payment[] }
export interface CatalogItem extends Named {
  category_id: string; category?: Named; unit_id: string; unit?: Named; description: string;
  selling_price: Money; cost_price: Money | null; is_active: boolean;
}
export type EventStatus = 'inquiry' | 'quotation_pending' | 'confirmed' | 'in_progress' | 'completed' | 'cancelled';
export interface Financials {
  price_source: 'agreed' | 'items'; items_total: Money; base_amount: Money; additional_charges: Money; discount: Money;
  net_revenue: Money; expenses: Money; profit: Money; margin: string | null; collected: Money; outstanding: Money;
  refund_due: Money; payment_status: string; is_actual: boolean;
  gst_rate: string | null; gst_inclusive: boolean; cgst: Money; sgst: Money; igst: Money; gst: Money; total: Money;
}
export interface EventView extends Named {
  customer_id: string; customer_name: string; customer_phone: string; customer_email: string;
  event_date: string; event_time: string; location: string; event_type: string; guests: number;
  description: string; notes: string; status: EventStatus; version: number;
  admin: Named | null; managers: Named[]; agreed_amount?: Money | null; cancellation_fee?: Money; financials?: Financials; gst?: EventGST;
}
export interface EventItem extends Named {
  catalog_item_id: string; unit: string; catalog_price: Money; quantity: string; unit_price: Money; total: Money; notes: string;
}
export interface Attachment { id: string; filename: string; content_type: string; size: number }
export interface Expense {
  id: string; event_id: string | null; category_id: string; category?: ExpenseCategory; title: string; description: string;
  amount: Money; quantity: string | null; expense_date: string; paid_date: string | null; payment_method: string; paid_by: string;
  notes: string; recurring_id: string | null; recorded_by: string; recorded_by_name: string; attachments: Attachment[];
}
export interface Recurring {
  id: string; category_id: string; category?: Named; title: string; amount: Money; frequency: string;
  start_date: string; next_due: string; is_active: boolean; notes: string;
}
export interface Payment {
  id: string; event_id: string; event_name: string; kind: 'advance' | 'payment' | 'refund' | 'reversal'; amount: Money; signed: Money;
  payment_date: string; method: string; reference: string; notes: string; reverses_id: string | null; reversed_by_id: string | null; received_by_name: string;
}
export interface Change { field: string; old: unknown; new: unknown }
export interface InvoiceLine { name: string; unit: string; quantity: string; unit_price: Money; total: Money }
export interface Party { name: string; address: string; phone: string; email: string; tax_id?: string }
export interface InvoiceDoc {
  business: Party; customer: Party; event: { name: string; date: string; location: string; guests: number };
  payment_details?: string; signatory?: string;
  number: string; invoice_date: string; pricing: 'items' | 'agreed'; lines: InvoiceLine[]; subtotal: Money; additional_charges: Money;
  discount: Money; total: Money; advances: Money; other_payments: Money; refunds: Money; balance: Money; terms: string; notes: string;
  gst?: Tax & { rate: string; inclusive: boolean; sac: string; place_of_supply: string; state_tax: string };
}
export interface InvoiceRevision {
  id: string; revision: number; status: string; total: Money; changes: Change[]; reason: string; user_name: string; user_role: string; created_at: string;
}
export interface Invoice {
  id: string; event_id: string; number: string; status: 'draft' | 'issued' | 'cancelled'; current_revision: number; total: Money;
  cancel_reason: string; created_at: string; event_name: string; customer_name: string; doc?: InvoiceDoc; revisions?: InvoiceRevision[]; outdated: boolean;
}
export interface Role extends Named { key: string; description: string; is_system: boolean; is_owner: boolean; permissions: string[] }
export interface Permission { key: string; group: string; description: string }
export interface User extends Named { email: string; phone: string; role_id: string; role?: Named; is_active: boolean }
export interface Audit {
  id: number; user_name: string; user_role: string; action: string; entity_type: string; event_id: string | null;
  summary: string; before: Record<string, unknown> | null; after: Record<string, unknown> | null; reason: string; created_at: string;
}
export interface Notice { id: string; type: string; title: string; body: string; event_id: string | null; read_at: string | null; created_at: string }
export interface Settings {
  business_name: string; address: string; phone: string; email: string; tax_id: string; timezone: string; week_starts_on: number;
  invoice_prefix: string; payment_terms: string; invoice_footer: string;
  invoice_layout?: Layout; payment_details?: string; signatory?: string;
  gst_enabled?: boolean; gst_rate?: string; gst_inclusive?: boolean; gst_sac?: string;
}
export interface Totals {
  income: Money; event_expenses: Money; gross_profit: Money; business_expenses: Money; total_expenses: Money; net: Money; margin: string | null;
}
export interface TrendPoint { label: string; from: string; to: string; income: Money; expenses: Money; net: Money }
export interface ReportEvent extends Financials { id: string; name: string; customer: string; date: string; status: EventStatus; counted: boolean }
export interface ReportExpense { id: string; event_id: string | null; event_name: string; title: string; category: string; date: string; amount: Money }
export interface Report {
  basis: 'event' | 'transaction'; include_upcoming: boolean; from: string; to: string; labels: Record<'basis' | 'income' | 'expenses' | 'net', string>;
  totals: Totals; estimate: Totals | null; previous: Totals; previous_from: string; previous_to: string; discounts: Money; additional_charges: Money;
  gst: (Tax & { value: Money; not_invoiced: number; invoices: { number: string }[] }) | null;
  payments: { advances: Money; payments: Money; refunds: Money; collected: Money };
  events_collected: Money; events_outstanding: Money; refunds_due: Money; receivable_now: Money; unpaid_expenses: Money;
  expense_groups: { group: string; amount: Money }[]; expense_categories: { name: string; group: string; amount: Money; share: string }[];
  largest_expenses: ReportExpense[]; counts: Record<string, number>; events: ReportEvent[]; trend: TrendPoint[]; monthly_trend: TrendPoint[];
}

export interface BackupStatus {
  last_at: string | null; last_by: string; files: number; file_bytes: number; files_permanent: boolean; drive_available: boolean;
  drive: { email: string; automatic: boolean; last_at: string | null; last_full_at: string | null; last_error: string } | null;
}
export interface BackupJob {
  id: string; state: 'working' | 'ready' | 'failed'; step: string; error: string; name: string; size: number;
  manifest: { files: number; invoices: number; missing_files: string[] } | null;
}

export type Layout = 'modern' | 'classic' | 'detailed' | 'minimal';
/** One mark on a printed page: millimetres, with text placed by its baseline and sized in points. */
export interface Mark { t: 'text' | 'rect' | 'line' | 'logo'; x: number; y: number; w?: number; h?: number; r?: number; s?: number; b?: boolean; a?: 'r' | 'c'; v?: string; c?: string; k?: string }
export interface Drawing { layout: Layout; logo: string | null; width: number; height: number; pages: { ops: Mark[] }[]; unprintable: boolean }

export interface Alert { key: string; kind: 'mine' | 'event' | 'payment' | 'completion' | 'bill'; at: string; title: string; body: string; event_id: string | null }
export interface Reminder { id: string; title: string; note: string; event_id: string | null; event_name: string; date: string; time: string; remind_at: string; done_at: string | null }
export interface ReminderSettings { at_time: string; week_before: boolean; day_before: boolean; same_day: boolean; payments: boolean; completion: boolean; bills: boolean }
export interface Reminders { settings: ReminderSettings; mine: Reminder[]; schedule: Alert[] }

export interface EventPart { name: string; events: number; revenue: Money; expenses: Money; profit: Money; margin: string | null }
export interface PerGuest { id?: string; name: string; guests: number; price: Money; cost: Money; profit: Money }
export interface ItemSales { id: string; name: string; unit: string; events: number; quantity: string; revenue: Money; average: Money; lowest: Money; highest: Money; price: Money; cost: Money | null; margin: string | null }
export interface Insights { report: Report; average: PerGuest | null; per_guest: PerGuest[]; types: EventPart[]; customers: EventPart[]; items: ItemSales[] }
