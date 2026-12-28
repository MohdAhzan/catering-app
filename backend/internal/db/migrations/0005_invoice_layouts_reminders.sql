-- How an invoice looks. Only the default: anyone can pick another when viewing one.
ALTER TABLE business_settings
  ADD invoice_layout  text NOT NULL DEFAULT 'modern',
  ADD payment_details text NOT NULL DEFAULT '', -- bank account or UPI, printed on invoices
  ADD signatory       text NOT NULL DEFAULT ''; -- name under the signature line

-- Kept in the database, not file storage, so it is in every backup.
CREATE TABLE business_logo (
  id         int PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  data       bytea NOT NULL, -- a small PNG made by the server
  updated_at timestamptz NOT NULL DEFAULT now()
);

-- Personal reminders. The phone shows them; nobody else sees them.
CREATE TABLE reminders (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  event_id   uuid REFERENCES events(id),
  title      text NOT NULL,
  note       text NOT NULL DEFAULT '',
  remind_at  timestamptz NOT NULL,
  done_at    timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX reminders_user ON reminders (user_id, remind_at);

-- What each person wants to be reminded of. No row = the defaults.
CREATE TABLE reminder_settings (
  user_id     uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  at_time     text NOT NULL DEFAULT '08:00',
  week_before boolean NOT NULL DEFAULT false,
  day_before  boolean NOT NULL DEFAULT true,
  same_day    boolean NOT NULL DEFAULT true,
  payments    boolean NOT NULL DEFAULT true,
  completion  boolean NOT NULL DEFAULT true,
  bills       boolean NOT NULL DEFAULT true
);
