# Integration

## External services

- Stripe (`code/api/internal/stripe`): hosted Checkout Sessions for one-off box plans and subscriptions, plus signed webhooks; the secret key and webhook secret stay server-side, `www-shop` never calls Stripe directly
- EasyPost (`code/api/internal/easypost`): shipping labels, created from the back-office order page through `POST /v1/orders/{id}/label`

## Calling conventions

- Checkout: `www-shop` posts to `POST /v1/checkout/session` (public) with a `box_plan_id` (one-off) or an optional `theme` (subscription); the API creates the Stripe Checkout Session and returns its URL, gated on the storefront by the `checkout_enabled` DB setting (`GET /v1/settings/public`, switched from the back-office)
- Webhooks: `POST /v1/webhooks/stripe` verifies the signature with `STRIPE_WEBHOOK_SECRET` and dedups events through the `stripe_webhook_events` table inside one transaction; handled events are `checkout.session.completed`, `invoice.paid`, `invoice.payment_failed`, `customer.subscription.updated` and `customer.subscription.deleted`, which write `customers`, `subscriptions` and `orders` rows (Postgres is the source of truth for the back-office)
- Config: `STRIPE_SECRET_KEY`, `STRIPE_WEBHOOK_SECRET`, `STRIPE_PUBLISHABLE_KEY`, `EASYPOST_API_KEY`, `EASYPOST_FROM_ADDRESS`, `EASYPOST_PARCEL` env vars, injected by Terraform into the Lambda; see [infra.md](infra.md); a missing webhook secret makes the webhook answer an error instead of processing unsigned events
- Failures: a failed webhook handler rolls back the transaction and answers `502` so Stripe retries; no retry inside the API's own outbound calls
- The back-office's "Outils dev" page seeds/cleans the `leads` table directly in Postgres; see [api.md](api.md) and [deployment.md](deployment.md)
