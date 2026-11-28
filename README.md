# Mejora

Mejora is a single-location, dine-in restaurant ordering system built to the Mejora FSD v1.0. It includes the customer ordering journey and a password-protected operator workspace.

## Stack

- Angular standalone components, TypeScript, Router, Reactive Forms, and Tailwind CSS
- Go, Gin, and GORM
- PostgreSQL with versioned SQL migrations
- Currency: IDR; dates are displayed in WIB (Asia/Jakarta)

## Requirements

- Node.js and npm versions accepted by `frontend/package.json`
- Go 1.27.3 or newer
- PostgreSQL 18, listening on `127.0.0.1:5432`

Check PostgreSQL before setup:

```powershell
pg_isready -h 127.0.0.1 -p 5432
```

## Database setup

For a new local database, connect as a PostgreSQL administrator and create `mejora`:

```powershell
psql -h 127.0.0.1 -p 5432 -U postgres -d postgres -c "CREATE DATABASE mejora OWNER postgres;"
```

Apply the migrations in order. Each migration runs in a transaction:

```powershell
psql -h 127.0.0.1 -p 5432 -U postgres -d mejora -v ON_ERROR_STOP=1 -1 -f backend/migrations/001_initial.sql
psql -h 127.0.0.1 -p 5432 -U postgres -d mejora -v ON_ERROR_STOP=1 -1 -f backend/migrations/002_order_request_hash.sql
psql -h 127.0.0.1 -p 5432 -U postgres -d mejora -v ON_ERROR_STOP=1 -1 -f backend/migrations/003_reusable_variant_names.sql
```

The migration files are for a fresh database; do not run `001_initial.sql` again on a database that already has the tables. For an existing database, apply only migrations that have not been applied yet.

After the migrations, run the catalogue seeder from the backend directory:

```powershell
cd C:\Mejora\backend
$env:DATABASE_URL = 'postgres://postgres@127.0.0.1:5432/mejora?sslmode=disable'
go run ./cmd/seed-data
```

It adds five categories with five dishes each, variants, five tables, and six realistic order records across the order statuses. It writes the bundled food photos to `backend/storage/app/public/menu` and stores their `/storage/menu/...` paths on the menu items. It is safe to run again: it updates only its named catalogue/table rows and does not rewrite existing order records. The sample orders are intended for a local development database; do not run this seeder against production data.

For the Laragon PostgreSQL installation used during development, `psql.exe` and `pg_isready.exe` are under `C:\laragon\bin\postgresql\18\bin` if they are not on `PATH`.

## Run locally

Open two PowerShell terminals. In the backend terminal, set the environment for this session. The password helper prompts without echoing the password; keep the password you enter for operator login.

```powershell
cd C:\Mejora\backend
$env:DATABASE_URL = 'postgres://postgres@127.0.0.1:5432/mejora?sslmode=disable'
$env:PORT = '8080'
$env:APP_ORIGIN = 'http://127.0.0.1:4200'
$env:COOKIE_SECURE = 'false'
$env:ENABLE_LOCAL_FIXTURES = 'true'
$env:SESSION_SECRET = (go run ./cmd/generate-secret)
$env:OPERATOR_PASSWORD_HASH = (go run ./cmd/hash-password)
go run ./cmd/server
```

`COOKIE_SECURE=false` and `ENABLE_LOCAL_FIXTURES=true` are allowed only for localhost development. The local fixture route exposes seeded tracking tokens only to loopback requests and is disabled unless explicitly enabled. When the browser's history is empty, the customer order-history screen imports the six sample tokens into that browser's local storage once. Use HTTPS, a secure cookie, and secrets from your deployment secret manager outside local development. Environment variables are read by the Go process; the example file is not loaded automatically.

In the frontend terminal:

```powershell
cd C:\Mejora\frontend
npm ci
npm start
```

Open <http://127.0.0.1:4200>. Angular proxies `/api` and `/storage` to Go at port `8080`. The API health check is <http://127.0.0.1:8080/api/v1/health>. Unlock the operator area at `/manage/orders` with the password entered when generating the hash. When deploying, route `/api` and `/storage` through the same public origin as the Angular app.

## Build

```powershell
cd C:\Mejora\frontend
npm run build

cd C:\Mejora\backend
go build ./...
```

## Project structure

```text
frontend/                 Angular app, customer and operator experiences
backend/cmd/server/       Gin API and request handlers
backend/cmd/hash-password/ Secure bcrypt password helper
backend/cmd/generate-secret/ Random session-secret helper
backend/internal/model/   GORM models and relationships
backend/migrations/       PostgreSQL schema, incremental migrations, and demo seed
```

PostgreSQL migrations are the schema source of truth. The application does not run `AutoMigrate` at startup.
