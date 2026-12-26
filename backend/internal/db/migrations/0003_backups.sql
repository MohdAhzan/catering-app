-- Partners always hold every permission; others can be given this one in Roles.
INSERT INTO permissions (sort, key, grp, description) VALUES
 (92,'backups.download','System','Back up and download all business data');

-- Each person connects their own Google Drive. The token is encrypted by the server.
CREATE TABLE google_drive_links (
  user_id         uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  email           text NOT NULL,
  token           bytea NOT NULL,
  automatic       boolean NOT NULL DEFAULT true,
  last_at         timestamptz, -- last backup of any kind that reached Drive
  last_full_at    timestamptz, -- last one that included photos and receipts
  last_attempt_at timestamptz,
  last_error      text NOT NULL DEFAULT '',
  created_at      timestamptz NOT NULL DEFAULT now()
);
