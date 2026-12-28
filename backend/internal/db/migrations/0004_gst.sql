-- GST is off until a partner turns it on. These are the defaults for new events.
ALTER TABLE business_settings
  ADD gst_enabled   boolean      NOT NULL DEFAULT false,
  ADD gst_rate      numeric(5,2) NOT NULL DEFAULT 5 CHECK (gst_rate > 0 AND gst_rate <= 40),
  ADD gst_inclusive boolean      NOT NULL DEFAULT false,
  ADD gst_sac       text         NOT NULL DEFAULT '996334';

-- Each event keeps its own copy, so changing the defaults never changes what an
-- existing customer owes. No rate = no GST.
ALTER TABLE events
  ADD gst_rate       numeric(5,2) CHECK (gst_rate > 0 AND gst_rate <= 40),
  ADD gst_inclusive  boolean NOT NULL DEFAULT false,
  ADD gst_state      text    NOT NULL DEFAULT '', -- where it is held: GST state code
  ADD gst_interstate boolean NOT NULL DEFAULT false; -- IGST instead of CGST + SGST

ALTER TABLE customers ADD tax_id text NOT NULL DEFAULT ''; -- GSTIN of a business customer

-- 'gst' = tax handed to the government. It was never income, so it is not a cost either.
ALTER TABLE expense_categories DROP CONSTRAINT expense_categories_report_group_check;
ALTER TABLE expense_categories ADD CONSTRAINT expense_categories_report_group_check
  CHECK (report_group IN ('groceries','labour','transport','equipment','overhead','miscellaneous','other','gst'));
