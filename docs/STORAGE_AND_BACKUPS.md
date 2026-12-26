# Storage and backups

## Where things live

| What | Where |
|---|---|
| Events, customers, payments, expenses, invoices, history | PostgreSQL (Neon) |
| Receipts, photos, documents | A private S3-compatible bucket (Neon Object Storage); without one, the folder `UPLOAD_DIR` |

The app never gets storage keys. Every file passes through the API, which checks who is asking. Buckets are created private.

## Turn on permanent file storage (Neon)

1. Neon Console → your project → **Connect** → **Storage** tab → **Parameters only**.
2. Copy these four into Render → your service → **Environment**, with the same names: `AWS_ENDPOINT_URL_S3`, `AWS_REGION`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`.
3. Save. The log should say `file storage ready`. The server makes the private bucket `catering-files` itself (`S3_BUCKET` changes the name).

Free plan: 5 GB per project, enough for roughly 10,000 receipt photos. Files uploaded before this are not moved.

**Undo:** remove the four variables. The app goes back to the disk; files in the bucket stay there but can't be opened until the variables return.

## Turn on Google Drive

Free. Without it, the app offers the phone's share list instead.

1. [console.cloud.google.com](https://console.cloud.google.com) → create a project → enable **Google Drive API**.
2. **Google Auth Platform**: fill in the app name and email, choose **External**.
3. **Data access**: add `openid`, `email` and `.../auth/drive.file`.
4. **Audience**: click **Publish app**. While it says "Testing", Google ends the connection after 7 days.
5. **Clients** → **Create client** → **Web application**. Authorised redirect URI, exactly: `https://YOUR-SERVICE.onrender.com/api/v1/google/callback`
6. Put `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET` in Render's environment. Outside Render also set `PUBLIC_URL`.
7. In the app: More → Backup → **Connect Google Drive**. Each partner connects their own account.

The app can only see files it made. Google access is stored encrypted with a key made from `JWT_SECRET`, so changing that secret means connecting again.

## What a backup holds

One ZIP: `data/*.csv` (every table), `files/` (receipts and photos, if included), `invoices/*.pdf`, `manifest.json` (counts, for checking). **Not included:** passwords, sign-ins and Google access. The ZIP is not encrypted, so keep it private.

- **By hand:** More → Backup. Needs the `backups.download` permission, which partners always have.
- **Automatic**, for each connected Google Drive: data and invoices daily, photos too once a week. The newest 14 daily and 4 weekly copies are kept; older ones go to the Drive bin.
- Partners get a reminder when there has been no backup for 7 days, and a message when an automatic one fails.
- Every backup is written to the activity log.

## Restore

Always into a **new, empty** database; the command refuses any other. The live one is never touched.

```bash
cd backend
go run ./cmd/server check-backup backup.zip        # is the file whole? needs no database
```

Make a new empty database (a new Neon project or branch database), then:

```bash
export DATABASE_URL="<the NEW database>"  JWT_SECRET="$(openssl rand -hex 32)"
go run ./cmd/server restore-backup backup.zip
go run ./cmd/server set-password                   # once for each person
```

Files go to `UPLOAD_DIR`, or to the bucket if the `AWS_*` variables are set. Look the result over, then point Render's `DATABASE_URL` at the new database. Practise this every few months.
