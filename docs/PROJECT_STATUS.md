# Project status

Last updated: 28 December 2026. **Current phase:** built and tested on a computer; next is testing on real phones.

## Completed and checked

| Area | How it was checked |
|---|---|
| Sign-in, sessions, roles, permissions, event isolation | API tests |
| Events, assignment and transfer, statuses, cancellation | API tests, browser |
| Catalog with price snapshots, item quantities and special prices | API tests, browser |
| Event, business and repeating expenses, receipts | API tests; event expenses and PDF receipt also in browser |
| Payments, refunds, corrections | API tests; payment and correction also in browser |
| Invoices: drafts, versions, comparison, PDF | API tests, browser, PDF viewed |
| Profit and cash reports, PDF and CSV | API tests against hand-worked figures, browser |
| Activity log, in-app notifications, settings | API tests; activity log also in browser |
| All pages, light and dark, 320 and 390 px wide | Opened as partner, admin and event manager in a browser |
| Permanent file storage | API tests against a local S3-compatible server, browser. **Not yet against Neon itself** |
| Backup and restore: phone/computer and Google Drive | Restored into an empty database and compared row by row; Drive tested against an imitation of Google. **Not yet with a real Google account or on a phone** |
| GST: switch, both price types, CGST + SGST or IGST, invoice, report | Calculation tests on 60,000 amounts, API tests, browser, PDF viewed. **Not reviewed by an accountant** |
| Invoice layouts (4), logo, company details, in-app view | Every layout tested for missing text and marks off the page; browser, PDF viewed |
| Reminders: settings, own reminders, schedule | API tests, browser. **The phone's own notifications have not been seen on a phone** |
| Charts and the Price and profit page | API tests for the figures, browser |
| Production Docker setup with HTTPS, backup, restore | Run once end to end on a computer |

## Partial

- **Android and iPhone:** both bundles build and Expo's project checks pass, but the app has **not been run on a phone or emulator**. Camera, photo picking, receipt upload, sharing PDFs, keyboard behaviour and secure storage need checking on real devices. Receipt upload was checked only by running Expo's upload encoder on a computer against the API.
- **Automated tests of the app's screens:** the browser workflow was run by script during development; that script is not part of the project. `npm test` covers formatting helpers only.

## Pending

- Your own app identifier in `mobile/app.json`, store accounts and listings
- Server and domain
- Push notifications sent from the server (needs a Firebase account)

## Known limitations

- **GST** covers sales only: one rate per event, no e-invoices, credit notes or tax due on advances. See [GST](GST.md).
- Invoice PDFs can't show Malayalam, Hindi or other Indian scripts yet.
- Reminders are set on the phone when the app is opened. A change made by someone else reaches this phone's reminders the next time it opens the app. Android may show one some minutes late to save battery.
- Rupees only. Needs a connection; there is no offline mode.
- No "forgot password" email. An administrator sets a new one.
- Failed sign-in limits are per server process.

## Known bugs

None known.

## Database changes

- `0001_init.sql` all tables · `0002_defaults.sql` permissions, roles, starter categories and units
- `0003_backups.sql` backup permission, Google Drive connections (only adds; the previous version still runs on it)
- `0004_gst.sql` GST settings, GST on events, customer GSTIN (only adds; existing events get no GST)
- `0005_invoice_layouts_reminders.sql` layout, payment details, signatory, logo, reminders (only adds)

## API changes

- First version, plus `/backups` and `/google/callback`. See API_DOCUMENTATION.md.

## Business rules assumed (please confirm)

1. Profit counts completed events only; upcoming ones are estimates.
2. A cancelled event earns only the amount kept; its costs still count.
3. Event managers can't see prices, payments or profit unless a partner turns that on.
4. Invoice numbers restart each April: `INV-2627-0001`.
5. Customers may overpay; the extra shows as a refund due.
