# Integration

## External services

- Stripe (`code/api/internal/stripe`): hosted Checkout Sessions for one-off box plans and subscriptions, plus signed webhooks; the secret key and webhook secret stay server-side, `www-shop` never calls Stripe directly
- EasyPost (`code/api/internal/easypost`): shipping labels, created from the back-office order page through `POST /v1/orders/{id}/label`

## Calling conventions

- Checkout: `www-shop` posts to `POST /v1/checkout/session` (public) with a `box_plan_id` (one-off) or an optional `theme` (subscription); the API creates the Stripe Checkout Session and returns its URL, gated on the storefront by the `checkout_enabled` DB setting (`GET /v1/settings/public`, switched from the back-office)
- First subscription order: Stripe sends `invoice.paid` before `checkout.session.completed` on a first payment, so `checkout.session.completed` (subscription mode, paid session) creates the subscription row and the first order from `session.invoice`; `invoice.paid` for an unknown subscription is a logged no-op, and every order insert is idempotent through `ON CONFLICT (stripe_invoice_id) DO NOTHING`
- Webhooks: `POST /v1/webhooks/stripe` verifies the signature with `STRIPE_WEBHOOK_SECRET` and dedups events through the `stripe_webhook_events` table inside one transaction; handled events are `checkout.session.completed`, `invoice.paid`, `invoice.payment_failed`, `customer.subscription.updated` and `customer.subscription.deleted`, which write `customers`, `subscriptions` and `orders` rows (Postgres is the source of truth for the back-office)
- Catalogue sync (#25, `routes/plan_stripe_sync.go`): box plan create/update and subscription plan create/update run inside one DB transaction that writes the row, calls Stripe, stores `stripe_product_id`/`stripe_price_id`, then commits; any Stripe error rolls everything back. A Product is created when `stripe_product_id` is empty (renamed on a name change); a Price is created when none exists or `price_cents` changed (one-time for box plans, `recurring[interval]=month` for the subscription plan, currency `eur`). Prices are immutable: the old Price is archived (`active=false`) after the commit, best effort and logged on failure, never deleted
- Backfill of rows created before the sync (empty ids): `POST /v1/stripe/sync-plans` as super-admin (e.g. `curl -X POST -H "Authorization: Bearer <super-admin jwt>" <api>/v1/stripe/sync-plans`), or simply re-save the plan in the back-office (an empty price id triggers the sync)
- Config: `STRIPE_SECRET_KEY`, `STRIPE_WEBHOOK_SECRET`, `STRIPE_PUBLISHABLE_KEY`, `EASYPOST_API_KEY`, `EASYPOST_FROM_ADDRESS`, `EASYPOST_PARCEL` env vars (plus the optional `STRIPE_API_BASE`, default `https://api.stripe.com`, overridden by tests to point at an `httptest` fake), injected by Terraform into the Lambda; see [infra.md](infra.md); a missing webhook secret makes the webhook answer an error instead of processing unsigned events
- Failures: a failed webhook handler rolls back the transaction and answers `502` so Stripe retries; no retry inside the API's own outbound calls
- The back-office's "Outils dev" page seeds/cleans the `leads` table directly in Postgres; see [api.md](api.md) and [deployment.md](deployment.md)

- Behind API Gateway HTTP API (payload format 2.0) the Lambda adapter splits every header value on commas, so `Stripe-Signature: t=...,v1=...` reaches the handler as two values and `Header.Get` only returns `t=...`. `StripeWebhook` therefore rebuilds the header with `strings.Join(req.Header.Values("Stripe-Signature"), ",")`. Symptom when missing: every real Stripe delivery on stg/prd answers `400 Invalid signature` while local tests and `stripe listen` pass.
