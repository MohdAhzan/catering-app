# Database

PostgreSQL. The source of truth is `backend/internal/db/migrations`. Files run in name order, once each, on start. **Never edit a migration that has run; add a new one.**

| Table | Holds | Worth knowing |
|---|---|---|
| `permissions`, `roles`, `role_permissions` | What each role may do | Partner (`is_owner`) always has everything |
| `users` | Accounts | Unique email, ignoring case. Deactivated, not deleted |
| `refresh_tokens` | Sign-in sessions | Hash only |
| `business_settings` | One row: name, timezone, invoice details, usual layout, payment details, signatory | |
| `business_logo` | One row at most: the logo as a small PNG | In the database so invoices never wait for file storage |
| `reminders`, `reminder_settings` | Each person's own reminders and choices | Seen only by that person |
| `customers` | Contacts | Unique phone when given |
| `item_categories`, `units`, `catalog_items` | Catalog | Deactivated, not deleted |
| `expense_categories` | Expense types | `scope`: event, business or both |
| `events` | Bookings | `version` detects conflicting edits; `agreed_amount` empty = price from items |
| ↳ GST on `events` | `gst_rate` empty = no GST | Copied from the settings when the event is made |
| `event_assignments` | Who manages an event, past and present | Ended, never removed |
| `event_items` | Items on an event | Own copy of name, unit and price |
| `expenses` | All costs | No `event_id` = business expense; no `paid_date` = unpaid bill |
| `recurring_expenses` | Templates for repeating bills | One expense per template per date, enforced |
| `payments` | Money ledger | Append-only |
| `invoice_counters`, `invoices` | Numbering per Indian financial year | One live invoice per event |
| `invoice_revisions` | Full copy of each version | Append-only |
| `audit_logs` | Who changed what, before and after | Append-only |
| `notifications` | In-app messages | |
| `attachments` | Receipt files | Content is in the bucket, or on disk in `UPLOAD_DIR` |
| `google_drive_links` | Google Drive connected by a person | Access is encrypted; never part of a backup |

Append-only tables have triggers that reject UPDATE, DELETE and TRUNCATE.
