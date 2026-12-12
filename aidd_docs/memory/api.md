# API

## Style

- REST over HTTP, `chi` router (`code/api/internal/app/app.go`), routes defined one file per group under `code/api/internal/routes/`
- Everything but `/health` is mounted under `/v1`; no further versioning

## Resources

- `/health`: liveness probe, no auth
- `/v1/auth`: `POST /login`, admin credential check against the `admins` table, issues a JWT — see [auth.md](auth.md)
- `/v1/admins`: `POST /`, `GET /`, `DELETE /{id}` — super-admin only, manages the `admins` table — see [auth.md](auth.md)
- `/v1/example`: sample protected routes (`/me`, `/db-check`) kept as a reference pattern
- `/v1/orders`: `GET /`, `GET /{id}`, `POST /{id}/label` (EasyPost shipping label), `POST /{id}/shipped` (also sends the shipping email once when mail is enabled, see integration.md), protected, read from the `orders` table (`itemsCount` and the detail `lineItems` come from `order_items` when present, else one line from `orders.box_plan_id`) — see [integration.md](integration.md)
- `/v1/customers`: `GET /`, `GET /{id}`, protected, read from the `customers` table
- `POST /v1/checkout/session`: public, creates a Stripe Checkout Session and answers `{url}`: `{type:"cart", items:[{box_plan_id, quantity}]}` (payment mode, quantity 1-10 per line, 1-10 lines, no duplicate box, otherwise `400`), `{type:"subscription", subscription_plan_id}` (subscription mode, any `theme` ignored, shipping address collected only for `box` and `box_app`) or the legacy `{type:"one_off", box_plan_id}` (a one-line cart); an unknown or inactive plan answers `404`; `POST /v1/webhooks/stripe`: public, signature-verified Stripe webhook receiver (deduplicated through `stripe_webhook_events`) — see [integration.md](integration.md)
- `/v1/leads`: `POST /`, public, stores a `www-shop` "Me prévenir" pre-launch form submission — see [database.md](database.md); `GET /`, protected, lists submissions for the back-office; `POST /seed` and `DELETE /seed`, protected and additionally gated on `APP_ENV == "stg"` exactly (403 on `loc` and `prd` too), populate/clean test rows directly in Postgres — Postgres only, see [deployment.md](deployment.md)
- `/v1/box-plans`: `GET /` (includes inactive), `POST /`, `PUT /{id}`, `DELETE /{id}` (soft delete, sets `active = false`), protected, CRUD over `box_plans` with snake_case bodies; `slug` is derived as `<theme>-niveau-<level>`, a duplicate theme/level returns `409`, and each create/update syncs to Stripe (see [integration.md](integration.md) "Catalogue sync"): a Stripe failure answers `502` with `Échec de la synchronisation Stripe : <message>` and saves or changes nothing, a missing `STRIPE_SECRET_KEY` answers `409`
- `/v1/subscription-plans`: `GET /`, `POST /`, `PUT /{id}`, protected, CRUD over `subscription_plans` (no delete, `active` toggle only; `frequency` is `monthly`; `kind` is required, one of `box`, `box_app`, `app_only`, and returned on every row; several plans can be active), same Stripe sync and error contract as box plans, with a recurring monthly Price
- `GET /v1/box-plans/public` and `GET /v1/subscription-plans/public`: public (no auth, registered in the public section of `app.go` beside the protected mounts), `active = true` rows only, ordered by theme/level (box) or id (subscription), `[]` when none; fields limited to `id`, `name`, `price_cents` plus `theme`/`level`/`slug`/`description` (box) or `kind`/`frequency` (subscription), never the Stripe ids, `active` or timestamps; consumed by `www-shop` `/formules`
- `POST /v1/stripe/sync-plans`: protected and super-admin only (inside the `auth.RequireSuperAdmin` group), one-off backfill of every box/subscription plan whose `stripe_product_id` or `stripe_price_id` is empty; answers `{synced, failed: [{table, id, error}]}`, idempotent (synced rows are skipped, a failing row does not block the others); `409` when Stripe is not configured
- `GET /v1/settings/public`: public, returns `{checkout_enabled}` read from `app_settings` (`no-store`, `false` when the row is missing, `502` on DB error); `PUT /v1/settings/checkout` with `{checkout_enabled: bool}`: JWT + super-admin only (`auth.RequireSuperAdmin` group plus the live DB check `requireLiveSuperAdmin`, so a deleted or demoted admin is refused even with a valid token; `403` for a plain admin, `400` without the boolean). `www-shop` reads the flag per request and fails closed
- `/v1/analytics`: `GET /sales`, protected, sales overview computed from the `orders` and `subscriptions` tables (revenue, orders, average order, subscription vs one-off revenue, active subscriptions, revenue by day, top products); `GET /posthog/overview`, protected, PostHog HogQL-derived overview (visitors, event counts, pageviews by day) cached per period; the "visitor → email" rate is sourced from the `leads` table count, not the PostHog event, for reliability
- `/v1/infra/staging`: `GET /status`, `POST /start`, `POST /migrate` — protected, controls the stg RDS instance and its on-demand migrations from the prd back-office; documented in full in [infra.md](infra.md)'s "Staging DB control exception", not duplicated here
- `/v1/app`: `GET /me`, protected by `auth.AppMiddleware` (app-user tokens only, `aud: "app"`) — a placeholder exercising the middleware ahead of GitHub #62's real app-user endpoints; see [auth.md](auth.md)

## Contracts

- No OpenAPI spec; the contract is the handler code
- Every response is JSON through `internal/httpjson`: `OK(w, status, v)` for success, `Error(w, status, message)` for `{"error": message}`
- No pagination convention; list endpoints (e.g. `/v1/orders`) return the full result set
- `/v1` is protected by default: `app.go` mounts two sibling `r.Group`s, one wrapped by `auth.Middleware` (admin routes, `aud: "backoffice"` required) and one by `auth.AppMiddleware` (`/v1/app`, `aud: "app"` required) — a token for one audience is rejected (`401`) by the other's group. `/health`, `/v1/auth/login`, `POST /v1/leads`, `POST /v1/credential-shares`, `POST /v1/checkout/session`, `POST /v1/webhooks/stripe`, `GET /v1/box-plans/public`, `GET /v1/subscription-plans/public` and `GET /v1/settings/public` are the only explicit public exceptions — everything else under `/v1`, including `GET /v1/leads` and all of `/v1/analytics`, requires `Authorization: Bearer <jwt>` for its own audience
- `/v1/admins` has an extra layer on top of that: `auth.RequireSuperAdmin` (JWT claim) plus a live DB re-check of the actor (`requireLiveSuperAdmin`), so a deleted or demoted super-admin's still-valid token is rejected immediately, not just at its next login — see [auth.md](auth.md)
- An unauthenticated route (`/v1/leads`) never returns a raw internal error (DB error strings, etc.) to the caller — log it server-side and return a generic message instead
