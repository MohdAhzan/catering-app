# API

Base address `/api/v1`. JSON in and out. Send `Authorization: Bearer <access_token>`. Money and quantities are strings (`"1250.50"`), dates `YYYY-MM-DD`.

Errors: `{"error":{"code":"…","message":"text you can show"}}` with 400 (invalid), 401 (sign in again), 403 (no permission), 404 (missing, or not yours to see), 409 (conflict), 429 (too many sign-in attempts).

Lists take `page` and `limit` and return `{data, total}`.

| Route | Notes |
|---|---|
| `POST /auth/login` | `{email, password}` → `{access_token, refresh_token, user}` |
| `POST /auth/refresh`, `/auth/logout` | `{refresh_token}`. Each refresh returns a new one; the old stops working |
| `GET /me`, `POST /me/password` | `{current, new}`; signs out everywhere |
| `GET /lookups` | Categories, units, payment methods, today's date for the business |
| `POST /lookups/:kind`, `PUT /lookups/:kind/:id` | kind: `item-categories`, `units`, `expense-categories` |
| `GET /notifications`, `POST /notifications/read`, `/notifications/:id/read` | |
| `GET POST /users`, `PUT /users/:id`, `GET /users/assignable` | |
| `GET POST /roles`, `PUT /roles/:id` | `{name, description, permissions[]}` |
| `GET PUT /settings` | |
| `GET /audit-logs` | `search, user_id, entity_type, entity_id, action, from, to` |
| `GET POST /items`, `PUT /items/:id` | `search, category_id, inactive` |
| `GET POST /customers`, `GET PUT /customers/:id` | Single customer includes events and payments |
| `GET POST /events`, `GET PUT DELETE /events/:id` | `search, status (comma separated), when, from, to, sort`. PUT needs `version` |
| `POST /events/:id/status` | `{status, reason, cancellation_fee}` |
| `POST /events/:id/assign` | `{user_ids[], reason}` replaces the current managers |
| `GET /events/:id/activity` | |
| `GET POST /events/:id/items`, `PUT DELETE …/items/:itemId` | `{items:[{catalog_item_id, quantity, unit_price?, notes, reason}]}` |
| `GET POST /events/:id/payments` | `{kind: advance, payment or refund, amount, payment_date, method, reference, notes, client_key}` |
| `POST /events/:id/payments/:paymentId/correct` | `{reason, replacement?}` |
| `GET POST /expenses`, `GET PUT DELETE /expenses/:id` | `event_id, scope=business, category_id, unpaid, search, from, to`; list adds `sum` |
| `GET POST /recurring-expenses`, `PUT /recurring-expenses/:id` | |
| `POST /events/:id/invoice` | Creates a draft from the event |
| `GET /invoices`, `/invoices/:id` | `search, status, event_id` |
| `POST /invoices/:id/finalize`, `/revise`, `/cancel` | Changing an issued invoice needs `reason` |
| `GET /invoices/:id/compare?from=1&to=2`, `/pdf?revision=2` | |
| `GET /reports/financial` | `preset` or `from` + `to`; `basis=event` or `transaction`; `include_upcoming` |
| `GET /reports/financial/pdf`, `/csv`, `/expenses?category=` | Same options |
| `GET POST /files`, `GET DELETE /files/:id` | Receipts: multipart `file`, `entity_type`, `entity_id`, `filename`. JPEG, PNG, WebP or PDF, checked from the content |
| `POST DELETE /settings/logo` | Upload field `file`: PNG or JPG, up to 5 MB |
| `GET /settings/invoice-preview?layout=` | Sample invoice, drawn as below |
| `GET /invoices/:id/preview?layout=&revision=` | The page as marks in millimetres, for drawing in the app. The PDF is drawn from the same marks |
| `GET /invoices/:id/pdf?layout=` | `modern`, `classic`, `detailed` or `minimal`; the business default if left out |
| `POST /items/bill-book` | Adds the 35 lines of the printed bill book; skips names that exist |
| `GET /reports/insights` | Same options as financial. Per guest, by type, by customer, item prices |
| `GET /reminders`, `PUT /reminders/settings` | The caller's own settings, reminders, and what the phone should show in the next 30 days (60 at most) |
| `POST /reminders`, `PUT DELETE /reminders/:id` | `title`, `note`, `date`, `time`, `event_id`, `done` |
| `PUT /settings/gst` | `enabled`, `gstin`, `rate`, `inclusive`, `sac`. Saving `/settings` never changes these |
| `gst` on `POST PUT /events` | `enabled`, `rate`, `inclusive`, `state`. Leave out for the business default (new) or no change (edit) |
| `GET /backups` | Last backup, file totals, Google Drive state. All `/backups` routes need `backups.download` |
| `POST /backups` | `to`: `phone` or `drive`; `with_files`. Works in the background; one at a time |
| `GET /backups/:id`, `/backups/:id/file` | Progress; the ZIP. Only for whoever started it, for one hour |
| `POST /backups/google/connect`, `PUT DELETE /backups/google` | Google's consent page address; `automatic` on or off; disconnect |
| `GET /google/callback` | Google returns here. No sign-in: a one-time code ties it to the person who asked |

`client_key` is any unique ID made by the app. Sending the same one twice returns the first record instead of creating another. Outside `/api/v1`: `GET /health` says the server is running and never touches the database, so it is safe to ping often. `GET /ready` also checks the database (503 if it is down); it wakes a sleeping database, so call it rarely.
