# Testing

## Strategy

- Unit tests across the Go API. Four frontend component-test suites exist so far: `src/pages/admins.test.tsx` (create-form submit, delete-confirm/cancel), `src/pages/credential-share.test.tsx`, `src/pages/dev-tools.test.tsx` (seed/cleanup quantity form, error display), and `src/components/layout/app-layout.test.tsx` (the `stgOnly` nav filter) — added because no browser-automation tool is available in this environment to exercise those click paths directly, see [auth.md](auth.md). No other integration, e2e, or frontend tests exist in any of the three frontends.

## Tools

- Go: standard `testing` package, no assertion library, no mocking, no coverage tooling wired up.
- `www-back-office`: Vitest + `@testing-library/react`/`user-event` (jsdom environment), network boundary (`@/lib/api`) mocked via `vi.mock`, real DOM/React/Radix otherwise.

## Conventions

- A Go package's tests live beside it as `<file>_test.go`.
- A `www-back-office` component's test lives beside it as `<file>.test.tsx`.

## Run

- `cd code/api && go test ./...`; plan tests wipe `box_plans`/`subscription_plans`, so point them at a disposable Postgres with `TEST_DB_PORT` (default `5433`) and use the `httptest` fake Stripe (`newFakeStripe`, via `STRIPE_API_BASE`), never a real Stripe account
- `routes/app_content_seed_test.go` (app content seeder) needs a disposable Postgres with all migrations (`TEST_DB_PORT`, e.g. a throwaway `postgres` container on a free port) and inserts then removes its own `box_plans`/buyer fixtures
- Notification tests (`internal/notifications`, `routes/app_notifications_test.go`) skip when Postgres or the `notifications` table (migration 027) is missing; apply all migrations to the disposable DB first
- Web Push tests (`internal/webpush`, `routes/app_push_test.go`) need migration 029 and skip without it; they use `httptest` as push service (the real library encrypts and signs against it, no outside network) and VAPID/subscription keys generated at test time. Run with `-race`; `cd code/www-app && npm test` covers `src/lib/__tests__/web-push.test.ts`
- Reminder tests (`internal/reminders`, `internal/app/jobs_test.go`) need migration 030 and skip without it (the 401/404 route tests need no database). Use a disposable Postgres on a free port with all migrations applied and `TEST_DB_PORT=<port>`, never 5433; assertions are per test user, except the batch test, which asserts the global summary and needs a database free of other eligible users
- `cd code/www-back-office && npm run test`

## Browser QA

- Entry: `cd code/www-back-office && npm run dev` (Vite); `cd code/www-shop && npm run dev` (`react-router dev`)
- Auth: back-office logs in via `POST /v1/auth/login` against the `admins` table (bootstrapped from `ADMIN_EMAIL` / `ADMIN_PASSWORD_HASH` on an empty table) — see [auth.md](auth.md)
- State: `leads` fixtures are seeded and torn down through the API's own endpoints, `POST /v1/leads/seed?count=N` and `DELETE /v1/leads/seed`, both blocked everywhere except `APP_ENV=stg`; see [deployment.md](deployment.md) for how the back-office detects stg to show the "Outils dev" page at all
