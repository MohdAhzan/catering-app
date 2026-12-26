# Architecture

```
mobile/   Expo app (Android, iPhone; browser build for development)
   │ HTTPS + JSON, short-lived access token
backend/  Go API  ──  PostgreSQL
   └ receipts in a private bucket (or on disk), served only through permission checks
```

## Backend

| Package | Job |
|---|---|
| `cmd/server` | Start-up, migrations, `create-partner`, `seed-demo`, `restore-backup`, `check-backup`, `set-password`, hourly jobs |
| `internal/finance` | Pure money and date-period rules. No database. **Every formula lives here.** |
| `internal/app` | Business operations: permissions, transactions, audit entries |
| `internal/httpapi` | Routes, input checks, error format |
| `internal/models` | Table structs |
| `internal/db` | Connection and SQL migrations |
| `internal/storage` | Uploaded files: disk or S3-compatible bucket |
| `internal/backup` | Backup ZIP, restore, Google Drive |
| `internal/pdf` | Invoice and report PDFs |

Services use GORM directly; there is no repository layer. Configuration is plain environment variables. Wiring is done by hand in `main.go`.

## Money rules

- Amounts are `numeric` in PostgreSQL, decimals in Go and strings in JSON. Never floating point. The app only formats; it never calculates totals.
- **Event price** = agreed amount if set, otherwise the item total. **Revenue** = price + extra charges − discount.
- **Profit counts completed events only**, plus any fee kept on cancelled events. Confirmed and running events are shown separately as estimates.
- **Outstanding** covers confirmed, running, completed and cancelled events, never enquiries.
- Reports have two labelled views:
  - *By event date*: an event's revenue and all its costs fall on the event's date; business expenses on their own date. This is the profit view.
  - *By payment date*: money when it actually moved. It is called net cash flow, never profit.
- Catalog prices are copied onto an event when an item is added. Later price changes don't touch it.
- Payments are never edited. A correction adds a reversal and, if needed, a replacement.
- Dates follow the business timezone in settings (default Asia/Kolkata), not the phone's.

## Security

- The server reloads the user, role and permissions on **every** request, so changes apply at once. Nothing the app says about roles is trusted.
- Events a person can't see return "not found", so their existence isn't revealed.
- Passwords use bcrypt. Access tokens last 15 minutes. Refresh tokens are stored hashed, replaced on each use, and reuse of an old one signs that session out.
- Tokens live in the phone's keychain/keystore.
- Repeated failed sign-ins are slowed per account and address. This is held in memory, so it is per server process.
- Activity log, payments and invoice versions reject updates and deletes inside PostgreSQL itself.
- Edits carry a version number, so two people can't silently overwrite each other's event changes. Money entries carry a one-time key, so a double tap saves once.

## App

- `src/app` pages (file name = address). Everything in `(app)` requires sign-in.
- `src/ui` shared building blocks; `src/lib` API, formatting, files.
- `src/features.ts` is the single list behind the **+** button and the **More** tab.

**To add a feature:** add the table (new migration file), the service in `internal/app`, the route, a page in `src/app/(app)`, and one line in `features.ts` with the permission it needs.
