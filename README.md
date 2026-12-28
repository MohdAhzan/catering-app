# Catering Manager

Events, costs, payments, invoices and profit for a catering business. One app for Android and iPhone (Expo / React Native) and a Go API with PostgreSQL.

More: [project status](docs/PROJECT_STATUS.md) · [architecture](docs/ARCHITECTURE.md) · [database](docs/DATABASE_SCHEMA.md) · [API](docs/API_DOCUMENTATION.md) · [roadmap](docs/DEVELOPMENT_ROADMAP.md)

## Run it on your computer

Needs Docker, Go 1.26+ and Node 22.13+.

```bash
docker compose up -d                       # database on port 5433

cd backend
cp .env.example .env                       # then set JWT_SECRET (openssl rand -hex 32)
go run ./cmd/server create-partner         # your own login; run once
go run ./cmd/server                        # API on port 8080
```

To look around with sample data first, run `go run ./cmd/server seed-demo` **instead of** `create-partner`. It only works on an empty database. Sign in as `partner@demo.test`, `admin@demo.test` or `manager@demo.test`, password `demo-pass-123`. Start over with a new database before real use.

In a second terminal:

```bash
cd mobile
npm install
npx expo start
```

## Open it on a phone

1. Install **Expo Go** from the App Store or Play Store.
2. Put the phone on the same Wi-Fi as the computer.
3. Scan the QR code: with the Camera app on iPhone, inside Expo Go on Android.

The app finds the API on the computer that serves it. If sign-in says it can't reach the server, the computer's firewall is probably blocking port 8080.

## Build the real apps

1. Change `com.example.cateringmanager` in `mobile/app.json` to an identifier you own (both places). **It can't be changed after the first store release.**
2. Put the API online (below). Installed apps need an `https://` address.
3. From `mobile/`:

```bash
npx eas-cli@latest login
npx eas-cli@latest init
npx eas-cli@latest env:set --name EXPO_PUBLIC_API_URL --value https://api.yourdomain.com --environment production --visibility plaintext
npx eas-cli@latest build --platform all --profile production
```

iPhone builds need an Apple Developer account and Play Store releases a Google Play account; both are paid. No Mac is needed.

### Test APK for Android phones

`preview` in `mobile/eas.json` builds an APK that installs straight from a link, no Play Store needed. Set the address for `--environment preview`, then:

```bash
npx eas-cli@latest build --platform android --profile preview
```

## Free hosting for testing

Render (API, Docker, root directory `backend`, health check `/health`) with Neon (PostgreSQL) works on their free plans. Set `DATABASE_URL` and `JWT_SECRET` on Render. The server sleeps when idle unless something pings `/health` every few minutes; never ping `/ready` that often, because it keeps Neon awake and uses up its free hours. **Receipt files are lost whenever it restarts until you turn on file storage**: see [Storage and backups](docs/STORAGE_AND_BACKUPS.md).

## Put the API online

On any Linux server with Docker, with a domain pointing at it and ports 80 and 443 open:

```bash
cp .env.example .env        # set DOMAIN, DB_PASSWORD and JWT_SECRET
docker compose --profile full up -d --build
docker compose --profile full exec api server create-partner
```

HTTPS certificates are set up and renewed automatically. To update: take a backup, get the new code, run the second command again. Database changes apply on start.

Changing `JWT_SECRET` later signs everyone out. Changing `DB_PASSWORD` later in `.env` alone does not change the password inside the existing database.

## Backups

Partners can save a backup to a phone or their own Google Drive from More → Backup; setup and restoring are in [Storage and backups](docs/STORAGE_AND_BACKUPS.md). The scripts below are for a server you run yourself with Docker.

```bash
scripts/backup.sh
```

This saves the database and receipts to `backups/<time>/` and checks the files are readable. Run it nightly:

```
0 2 * * *  /path/to/CateringApp/scripts/backup.sh >> /var/log/catering-backup.log 2>&1
```

- **Copy the folder off the server** (another machine or cloud storage). It holds customer and financial data, so keep it private.
- Nothing is deleted automatically. A sensible rule is 14 daily and 12 monthly copies.
- Once a month, prove a backup works: `scripts/restore.sh backups/<time> restore_check`. It restores into a new database and never touches the live one.

To go live on a restored database: stop the API (`docker compose --profile full stop api`), rename the databases with `ALTER DATABASE … RENAME TO …` through `docker compose exec db psql -U catering postgres`, unpack `uploads.tar` into the uploads volume, then start the API again.

## Invoices and reminders

Partners set the company name, address, logo, bank details, signatory and usual layout under **More → Company and invoices**. Anyone who can print an invoice can pick another layout while viewing or sharing it. Issued invoices keep the details they were issued with.

Reminders are under **More → Reminders**. They are shown by the phone itself, so they need no paid service, and are brought up to date whenever the app is opened.

## GST

Off by default. How it works and what it leaves out: [GST](docs/GST.md).

## Tests

```bash
cd backend && TEST_DATABASE_URL="postgres://catering:catering@localhost:5433/postgres?sslmode=disable" go test -race ./...
cd mobile && npm test && npm run typecheck && npx expo lint
```

The API tests create their own temporary databases next to the real one and remove them.
