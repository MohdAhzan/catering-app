-- Core schema. Money is NUMERIC(14,2) everywhere; quantities are NUMERIC(12,3).

-- ── Access control ──────────────────────────────────────────────────────────
CREATE TABLE permissions (
  key         text PRIMARY KEY,
  grp         text NOT NULL,
  description text NOT NULL,
  sort        int  NOT NULL DEFAULT 0
);

CREATE TABLE roles (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  key         text NOT NULL UNIQUE,
  name        text NOT NULL,
  description text NOT NULL DEFAULT '',
  is_system   boolean NOT NULL DEFAULT false, -- built in, cannot be deleted
  is_owner    boolean NOT NULL DEFAULT false, -- always holds every permission
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE role_permissions (
  role_id        uuid NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
  permission_key text NOT NULL REFERENCES permissions(key) ON DELETE CASCADE,
  PRIMARY KEY (role_id, permission_key)
);

CREATE TABLE users (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name          text NOT NULL,
  email         text NOT NULL,
  phone         text NOT NULL DEFAULT '',
  password_hash text NOT NULL,
  role_id       uuid NOT NULL REFERENCES roles(id),
  is_active     boolean NOT NULL DEFAULT true,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email_key ON users (lower(email));

CREATE TABLE refresh_tokens (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  family_id  uuid NOT NULL,
  token_hash text NOT NULL UNIQUE,
  expires_at timestamptz NOT NULL,
  revoked_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX refresh_tokens_user ON refresh_tokens (user_id);
CREATE INDEX refresh_tokens_family ON refresh_tokens (family_id);

-- ── Settings (single row) ───────────────────────────────────────────────────
CREATE TABLE business_settings (
  id             int PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  business_name  text NOT NULL DEFAULT 'My Catering Business',
  address        text NOT NULL DEFAULT '',
  phone          text NOT NULL DEFAULT '',
  email          text NOT NULL DEFAULT '',
  tax_id         text NOT NULL DEFAULT '',
  timezone       text NOT NULL DEFAULT 'Asia/Kolkata',
  week_starts_on int  NOT NULL DEFAULT 1 CHECK (week_starts_on BETWEEN 0 AND 6),
  invoice_prefix text NOT NULL DEFAULT 'INV',
  payment_terms  text NOT NULL DEFAULT '',
  invoice_footer text NOT NULL DEFAULT '',
  updated_at     timestamptz NOT NULL DEFAULT now()
);
INSERT INTO business_settings (id) VALUES (1);

-- ── Master data ─────────────────────────────────────────────────────────────
CREATE TABLE customers (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name       text NOT NULL,
  phone      text NOT NULL DEFAULT '',
  email      text NOT NULL DEFAULT '',
  address    text NOT NULL DEFAULT '',
  notes      text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz
);
CREATE INDEX customers_name ON customers (lower(name));
CREATE UNIQUE INDEX customers_phone_key ON customers (phone) WHERE phone <> '' AND deleted_at IS NULL;

CREATE TABLE item_categories (
  id        uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name      text NOT NULL,
  is_active boolean NOT NULL DEFAULT true,
  sort      int NOT NULL DEFAULT 100
);
CREATE UNIQUE INDEX item_categories_name ON item_categories (lower(name));

CREATE TABLE units (
  id        uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name      text NOT NULL,
  is_active boolean NOT NULL DEFAULT true,
  sort      int NOT NULL DEFAULT 100
);
CREATE UNIQUE INDEX units_name ON units (lower(name));

-- report_group is what the monthly report rolls custom categories up into.
CREATE TABLE expense_categories (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name         text NOT NULL,
  scope        text NOT NULL DEFAULT 'both' CHECK (scope IN ('event','business','both')),
  report_group text NOT NULL DEFAULT 'other'
               CHECK (report_group IN ('groceries','labour','transport','equipment','overhead','miscellaneous','other')),
  is_active    boolean NOT NULL DEFAULT true,
  sort         int NOT NULL DEFAULT 100
);
CREATE UNIQUE INDEX expense_categories_name ON expense_categories (lower(name));

CREATE TABLE catalog_items (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name          text NOT NULL,
  category_id   uuid NOT NULL REFERENCES item_categories(id),
  unit_id       uuid NOT NULL REFERENCES units(id),
  description   text NOT NULL DEFAULT '',
  selling_price numeric(14,2) NOT NULL CHECK (selling_price >= 0),
  cost_price    numeric(14,2) CHECK (cost_price >= 0),
  is_active     boolean NOT NULL DEFAULT true,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX catalog_items_name ON catalog_items (lower(name));
CREATE INDEX catalog_items_category ON catalog_items (category_id);

-- ── Events ──────────────────────────────────────────────────────────────────
CREATE TABLE events (
  id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name               text NOT NULL,
  customer_id        uuid NOT NULL REFERENCES customers(id),
  event_date         date NOT NULL,
  event_time         text NOT NULL DEFAULT '',
  location           text NOT NULL DEFAULT '',
  event_type         text NOT NULL DEFAULT '',
  guests             int  NOT NULL DEFAULT 0 CHECK (guests >= 0),
  description        text NOT NULL DEFAULT '',
  notes              text NOT NULL DEFAULT '',
  admin_id           uuid REFERENCES users(id),
  -- NULL means "price from the item list"; a value is a fixed quote.
  agreed_amount      numeric(14,2) CHECK (agreed_amount >= 0),
  discount           numeric(14,2) NOT NULL DEFAULT 0 CHECK (discount >= 0),
  additional_charges numeric(14,2) NOT NULL DEFAULT 0 CHECK (additional_charges >= 0),
  -- Amount the business keeps if the event is cancelled.
  cancellation_fee   numeric(14,2) NOT NULL DEFAULT 0 CHECK (cancellation_fee >= 0),
  status             text NOT NULL DEFAULT 'inquiry'
                     CHECK (status IN ('inquiry','quotation_pending','confirmed','in_progress','completed','cancelled')),
  version            int NOT NULL DEFAULT 1,
  created_by         uuid NOT NULL REFERENCES users(id),
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  deleted_at         timestamptz
);
CREATE INDEX events_date ON events (event_date) WHERE deleted_at IS NULL;
CREATE INDEX events_customer ON events (customer_id);
CREATE INDEX events_status ON events (status) WHERE deleted_at IS NULL;

CREATE TABLE event_assignments (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  event_id      uuid NOT NULL REFERENCES events(id),
  user_id       uuid NOT NULL REFERENCES users(id),
  assigned_by   uuid NOT NULL REFERENCES users(id),
  assigned_at   timestamptz NOT NULL DEFAULT now(),
  unassigned_at timestamptz,
  unassigned_by uuid REFERENCES users(id),
  reason        text NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX event_assignments_active ON event_assignments (event_id, user_id) WHERE unassigned_at IS NULL;
CREATE INDEX event_assignments_user ON event_assignments (user_id) WHERE unassigned_at IS NULL;

CREATE TABLE event_items (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  event_id        uuid NOT NULL REFERENCES events(id),
  catalog_item_id uuid NOT NULL REFERENCES catalog_items(id),
  name            text NOT NULL,             -- snapshot
  unit            text NOT NULL,             -- snapshot
  catalog_price   numeric(14,2) NOT NULL,    -- snapshot, shows when a price was negotiated
  quantity        numeric(12,3) NOT NULL CHECK (quantity > 0),
  unit_price      numeric(14,2) NOT NULL CHECK (unit_price >= 0),
  total           numeric(14,2) NOT NULL,
  notes           text NOT NULL DEFAULT '',
  created_by      uuid NOT NULL REFERENCES users(id),
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT event_items_total CHECK (total = round(quantity * unit_price, 2))
);
CREATE INDEX event_items_event ON event_items (event_id);

-- ── Expenses ────────────────────────────────────────────────────────────────
CREATE TABLE recurring_expenses (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  category_id    uuid NOT NULL REFERENCES expense_categories(id),
  title          text NOT NULL,
  amount         numeric(14,2) NOT NULL CHECK (amount > 0),
  frequency      text NOT NULL CHECK (frequency IN ('weekly','monthly','yearly')),
  start_date     date NOT NULL,
  occurrences    int  NOT NULL DEFAULT 0,   -- how many have been generated
  next_due       date NOT NULL,
  is_active      boolean NOT NULL DEFAULT true,
  notes          text NOT NULL DEFAULT '',
  created_by     uuid NOT NULL REFERENCES users(id),
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now()
);

-- One table for both kinds, so an expense can never be counted twice:
-- event_id set = event expense, event_id NULL = business-wide overhead.
CREATE TABLE expenses (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  event_id       uuid REFERENCES events(id),
  category_id    uuid NOT NULL REFERENCES expense_categories(id),
  title          text NOT NULL,
  description    text NOT NULL DEFAULT '',
  amount         numeric(14,2) NOT NULL CHECK (amount > 0),
  quantity       numeric(12,3),
  expense_date   date NOT NULL,              -- when the cost was incurred
  paid_date      date,                       -- when money left; NULL = still unpaid
  payment_method text NOT NULL DEFAULT 'cash',
  paid_by        text NOT NULL DEFAULT '',
  notes          text NOT NULL DEFAULT '',
  recurring_id   uuid REFERENCES recurring_expenses(id),
  client_key     uuid UNIQUE,                -- makes retries / double taps safe
  recorded_by    uuid NOT NULL REFERENCES users(id),
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now(),
  deleted_at     timestamptz
);
CREATE INDEX expenses_event ON expenses (event_id) WHERE deleted_at IS NULL;
CREATE INDEX expenses_date ON expenses (expense_date) WHERE deleted_at IS NULL;
CREATE INDEX expenses_paid ON expenses (paid_date) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX expenses_recurring_once ON expenses (recurring_id, expense_date) WHERE recurring_id IS NOT NULL;

-- ── Payments (append-only ledger) ───────────────────────────────────────────
CREATE TABLE payments (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  event_id     uuid NOT NULL REFERENCES events(id),
  kind         text NOT NULL CHECK (kind IN ('advance','payment','refund','reversal')),
  amount       numeric(14,2) NOT NULL CHECK (amount > 0),
  signed       numeric(14,2) NOT NULL,       -- effect on money collected
  payment_date date NOT NULL,
  method       text NOT NULL DEFAULT 'cash',
  reference    text NOT NULL DEFAULT '',
  notes        text NOT NULL DEFAULT '',
  reverses_id  uuid UNIQUE REFERENCES payments(id), -- a payment can be reversed once
  client_key   uuid UNIQUE,
  received_by  uuid NOT NULL REFERENCES users(id),
  created_at   timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT payments_signed CHECK (abs(signed) = amount),
  CONSTRAINT payments_reversal CHECK ((kind = 'reversal') = (reverses_id IS NOT NULL))
);
CREATE INDEX payments_event ON payments (event_id);
CREATE INDEX payments_date ON payments (payment_date);

-- ── Invoices ────────────────────────────────────────────────────────────────
CREATE TABLE invoice_counters (
  fiscal_year text PRIMARY KEY,
  last_number int NOT NULL
);

CREATE TABLE invoices (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  event_id         uuid NOT NULL REFERENCES events(id),
  number           text NOT NULL UNIQUE,
  status           text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','issued','cancelled')),
  current_revision int NOT NULL DEFAULT 1,
  total            numeric(14,2) NOT NULL,
  cancel_reason    text NOT NULL DEFAULT '',
  issued_at        timestamptz,
  created_by       uuid NOT NULL REFERENCES users(id),
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX invoices_one_live ON invoices (event_id) WHERE status <> 'cancelled';

-- snapshot holds the whole printed document, so any version can be re-printed.
CREATE TABLE invoice_revisions (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  invoice_id  uuid NOT NULL REFERENCES invoices(id),
  event_id    uuid NOT NULL REFERENCES events(id),
  revision    int NOT NULL,
  status      text NOT NULL,
  total       numeric(14,2) NOT NULL,
  snapshot    jsonb NOT NULL,
  changes     jsonb NOT NULL DEFAULT '[]',
  reason      text NOT NULL DEFAULT '',
  user_id     uuid NOT NULL REFERENCES users(id),
  user_name   text NOT NULL,
  user_role   text NOT NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  UNIQUE (invoice_id, revision)
);

-- ── Audit, notifications, files ─────────────────────────────────────────────
CREATE TABLE audit_logs (
  id          bigserial PRIMARY KEY,
  user_id     uuid,                          -- NULL = the system itself
  user_name   text NOT NULL,
  user_role   text NOT NULL,
  action      text NOT NULL,
  entity_type text NOT NULL,
  entity_id   text NOT NULL,
  event_id    uuid,
  summary     text NOT NULL,
  before      jsonb,
  after       jsonb,
  reason      text NOT NULL DEFAULT '',
  metadata    jsonb,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_logs_event ON audit_logs (event_id, id DESC);
CREATE INDEX audit_logs_entity ON audit_logs (entity_type, entity_id);
CREATE INDEX audit_logs_user ON audit_logs (user_id, id DESC);

CREATE TABLE notifications (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  type       text NOT NULL,
  title      text NOT NULL,
  body       text NOT NULL DEFAULT '',
  event_id   uuid REFERENCES events(id),
  dedupe_key text,
  read_at    timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (user_id, dedupe_key)
);
CREATE INDEX notifications_user ON notifications (user_id, created_at DESC);

CREATE TABLE attachments (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  entity_type  text NOT NULL CHECK (entity_type IN ('expense','payment','event')),
  entity_id    uuid NOT NULL,
  event_id     uuid REFERENCES events(id),
  filename     text NOT NULL,
  content_type text NOT NULL,
  size         bigint NOT NULL,
  storage_key  text NOT NULL,
  uploaded_by  uuid NOT NULL REFERENCES users(id),
  created_at   timestamptz NOT NULL DEFAULT now(),
  deleted_at   timestamptz
);
CREATE INDEX attachments_entity ON attachments (entity_type, entity_id) WHERE deleted_at IS NULL;

-- History tables reject UPDATE, DELETE and TRUNCATE, whatever the application does.
CREATE FUNCTION reject_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION '% is append-only', TG_TABLE_NAME;
END $$;
CREATE TRIGGER audit_logs_append_only        BEFORE UPDATE OR DELETE OR TRUNCATE ON audit_logs        FOR EACH STATEMENT EXECUTE FUNCTION reject_change();
CREATE TRIGGER payments_append_only          BEFORE UPDATE OR DELETE OR TRUNCATE ON payments          FOR EACH STATEMENT EXECUTE FUNCTION reject_change();
CREATE TRIGGER invoice_revisions_append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON invoice_revisions FOR EACH STATEMENT EXECUTE FUNCTION reject_change();
