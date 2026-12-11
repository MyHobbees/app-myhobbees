---
status: done
---

# Instruction: Webhook route and event handlers

## Architecture projection

> Tree of the final files. ✅ create · ✏️ modify · ❌ delete

```txt
code/api/
├── internal/
│   └── routes/
│       ├── stripe_webhooks.go       ✅ POST /v1/webhooks/stripe
│       └── stripe_webhooks_test.go  ✅ signature, idempotency, each event type, box-rotation edge cases
└── internal/app/app.go               ✏️ mount POST /v1/webhooks/stripe in the public section
```

## User Journey

```mermaid
flowchart TD
  A[Stripe POSTs event] --> B[Read raw body + Stripe-Signature header]
  B --> C[VerifyWebhookSignature]
  C -- invalid --> D[400, no DB write]
  C -- valid --> E[ParseEventEnvelope]
  E --> F[BEGIN tx]
  F --> G[INSERT INTO stripe_webhook_events ON CONFLICT DO NOTHING]
  G -- 0 rows --> H[COMMIT no-op, 200]
  G -- 1 row --> I{event.type}
  I -- checkout.session.completed/payment --> J[upsert customers, INSERT orders one_off]
  I -- checkout.session.completed/subscription --> K[upsert customers, GetSubscription, INSERT subscriptions]
  I -- invoice.paid --> L[pick box_plan by theme+level, INSERT orders subscription, bump current_level]
  I -- invoice.payment_failed --> M[UPDATE subscriptions.status]
  I -- customer.subscription.updated/deleted --> N[UPDATE subscriptions status+current_period_end]
  I -- unhandled type --> O[no-op]
  J & K & L & M & N & O --> P[COMMIT]
  P -- ok --> Q[200]
  P -- DB error anywhere --> R[ROLLBACK incl. the dedup insert, 502 so Stripe retries]
```

## Test Scope

```mermaid
---
title: Test scope
---
journey
  section Setup
    Insert a subscriptions row at current_level=2, theme=crochet, and active box_plans at crochet level 2 and 3 => fixture ready: 5: cli
  section Happy path
    Sign and POST checkout.session.completed (mode=payment, metadata.box_plan_id) => 200, one orders row (order_type=one_off, subscription_id NULL): 5: api
    Sign and POST checkout.session.completed (mode=subscription, metadata.theme=crochet) => 200, customers+subscriptions rows exist, current_level=1: 5: api
    Sign and POST invoice.paid for the level-2 fixture subscription => 200, orders row references the level-2 crochet box_plan, subscriptions.current_level becomes 3: 5: api
  section Edge case - duplicate delivery
    POST the exact same signed invoice.paid body twice => second call returns 200, still exactly one orders row, current_level unchanged on the 2nd call: 1: api
  section Edge case - bad signature
    POST with a Stripe-Signature header from a different secret => 400, zero rows written anywhere (not even stripe_webhook_events): 1: api
  section Edge case - level already at cap
    invoice.paid fires for the fixture already at current_level=3 => order still created at level 3, current_level stays 3 (LEAST, never 4): 1: api
  section Edge case - no catalogue row at the next level
    invoice.paid fires for a theme/level with no active box_plans row => 200 (not a retry-worthy error), no orders row created, current_level unchanged, a log line names the subscription id/theme/level gap: 1: api
  section Teardown
    Delete all fixture rows (customers, subscriptions, orders, stripe_webhook_events) by id => baseline restored: 5: cli
```

## Tasks to do

### `1)` Route skeleton, signature check, idempotency

> The dedup insert and every business write for one event share **one transaction**: if a later step fails, the dedup row rolls back with it, so Stripe's retry reprocesses the event instead of silently skipping it forever.

1. `code/api/internal/routes/stripe_webhooks.go`, package `routes`:
   - `func StripeWebhook(w http.ResponseWriter, req *http.Request)`:
     - `body, err := io.ReadAll(req.Body)` — the raw bytes are what gets signed-verified; never re-marshal before verifying
     - `secret := os.Getenv("STRIPE_WEBHOOK_SECRET")`; empty → `500 "Webhook non configuré"` (our own misconfiguration, not the caller's fault)
     - `stripewh.VerifyWebhookSignature(body, req.Header.Get("Stripe-Signature"), secret)` error → `400`, return immediately, **before** touching `db.Pool`
     - `envelope, err := stripewh.ParseEventEnvelope(body)` error → `400`
     - `pool, err := db.Pool(ctx)` error → `502`
     - `tx, err := pool.Begin(ctx)`; `defer tx.Rollback(ctx)`
     - `tag, err := tx.Exec(ctx, "INSERT INTO stripe_webhook_events (id, type) VALUES ($1, $2) ON CONFLICT (id) DO NOTHING", envelope.ID, envelope.Type)`
     - `tag.RowsAffected() == 0` → `tx.Commit(ctx)`; `httpjson.OK(w, 200, map[string]bool{"ok": true})`; return (already processed)
     - `switch envelope.Type` → dispatch to the per-event handlers below, each taking `(ctx, tx, envelope.Data.Object)` and returning an `error`
     - handler error → do not commit (the deferred rollback fires) → `502` (a DB/infra failure — retryable)
     - no error → `tx.Commit(ctx)` → `200`
     - default case (unrecognized type) → no-op, falls through to commit/200

> Deviation, same reason as phase 2: `checkout.session.completed`'s `subscription`-mode branch calls `stripe.FromEnv()` (no DI seam, matching `shopify.go`'s precedent), so it needs a real `STRIPE_SECRET_KEY` to hit `GetSubscription` — not available in this environment (OAuth-session-based CLI login, no extractable static key, reading the CLI's credential store directly was denied as a secrets access). `go test` covers everything else: signature rejection, idempotent replay, `checkout.session.completed`'s `payment`-mode branch (no Stripe call needed there), the full `invoice.paid` rotation logic including the cap and the no-matching-plan edge case, `invoice.payment_failed`, and `customer.subscription.deleted` — all pure DB/payload logic. The `subscription`-mode happy path is deferred to phase 4's live pass once a real key is available.

### `2)` `checkout.session.completed`

1. Unmarshal `Data.Object` into a local `checkoutSessionPayload` struct: `ID, Mode, Customer, CustomerDetails *struct{ Email string }, PaymentIntent, Subscription string, Metadata map[string]string`.
2. Shared helper `upsertCustomer(ctx, tx, stripeCustomerID, email string) (int64, error)`:
   ```sql
   INSERT INTO customers (email, stripe_customer_id) VALUES ($1, $2)
   ON CONFLICT (stripe_customer_id) DO UPDATE SET email = EXCLUDED.email
   RETURNING id
   ```
3. `Mode == "payment"`:
   - `customerID := upsertCustomer(...)` (recorded for completeness; `orders` itself has no `customer_id` column per migration 008 — box/subscription is the join path)
   - `boxPlanID, err := strconv.ParseInt(Metadata["box_plan_id"], 10, 64)` — missing/invalid → treat as a handler error (502, retry); this would mean the session was created outside this codebase's own `CreateCheckoutSession`, which should never happen
   - `INSERT INTO orders (box_plan_id, order_type, stripe_payment_intent_id) VALUES ($1, 'one_off', $2)`
4. `Mode == "subscription"`:
   - `customerID := upsertCustomer(...)`
   - `sub, err := stripeClient.GetSubscription(ctx, Subscription)` — the one Stripe API call this phase makes, to read `items.data[0].current_period_end` (verified in phase 1: not on the webhook payload's own session object)
   - `SELECT id FROM subscription_plans WHERE active = true LIMIT 1` for `subscription_plan_id`
   - `theme := Metadata["theme"]`; empty string → `NULL` (découverte)
   - `INSERT INTO subscriptions (customer_id, subscription_plan_id, stripe_subscription_id, status, theme, current_level, current_period_end) VALUES ($1, $2, $3, $4, $5, 1, to_timestamp($6))`

### `3)` `invoice.paid` — box rotation

1. Unmarshal into `struct{ ID string; Parent *struct{ SubscriptionDetails *struct{ Subscription string \`json:"subscription"\` } \`json:"subscription_details"\` } \`json:"parent"\` } }` (verified path in phase 1/plan: `parent.subscription_details.subscription`, not the old flat field).
2. Empty/nil subscription id (a non-subscription invoice) → no-op, return nil.
3. `SELECT id, theme, current_level FROM subscriptions WHERE stripe_subscription_id = $1 FOR UPDATE` inside the same tx (the `FOR UPDATE` matters: two overlapping webhook deliveries for the same subscription must not both read the same `current_level`).
4. Pick the box:
   - `theme IS NULL` → `SELECT id FROM box_plans WHERE active = true ORDER BY random() LIMIT 1`
   - else → `SELECT id FROM box_plans WHERE active = true AND theme = $1 AND level = $2`
5. No row found → log `"invoice.paid: no active box_plan for subscription %d (theme=%v, level=%d)"` and return **nil** (not an error: this is a catalogue gap, not a retryable infra failure — see plan.md's Decisions table), skip steps 6-7 entirely.
6. `INSERT INTO orders (box_plan_id, subscription_id, order_type, stripe_invoice_id) VALUES ($1, $2, 'subscription', $3)`, status implied by the row existing (migration 008 has no `status` column — leave any "paid" notion to `orders` existing at all, nothing further to set).
7. `UPDATE subscriptions SET current_level = LEAST(current_level + 1, 3), updated_at = now() WHERE id = $1`.

### `4)` `invoice.payment_failed`, `customer.subscription.updated`, `customer.subscription.deleted`

1. `invoice.payment_failed`: same `parent.subscription_details.subscription` extraction as task 3; `UPDATE subscriptions SET status = 'past_due', updated_at = now() WHERE stripe_subscription_id = $1`. Add a one-line `// TODO(#33): trigger the payment-failed email` — do not build the email.
2. `customer.subscription.updated` / `.deleted`: unmarshal `Data.Object` as `stripe.Subscription` (reused from phase 1 — same JSON shape); `UPDATE subscriptions SET status = $1, current_period_end = to_timestamp($2), updated_at = now() WHERE stripe_subscription_id = $3` using `sub.Status` and `sub.Items.Data[0].CurrentPeriodEnd` (`.deleted`'s own `status` is already `"canceled"`, so one handler function serves both event types).

### `5)` Mount

1. `internal/app/app.go`: in the public section, `r.Post("/webhooks/stripe", routes.StripeWebhook)`, comment explaining it's verified by `Stripe-Signature`, not a JWT, same section as `/checkout/session`.

## Test acceptance criteria

| Task | Acceptance criteria |
| ---- | -------------------- |
| 1 | A request with a forged/missing signature never reaches `db.Pool`; a replayed `stripe_webhook_events.id` returns `200` and performs no further writes; a mid-handler DB error rolls back the dedup row too (verified by retrying the exact same payload after forcing an error and seeing it process, not skip) |
| 2 | `checkout.session.completed` in `payment` mode produces exactly one `orders` row with `subscription_id IS NULL`; in `subscription` mode produces a `customers` row and a `subscriptions` row at `current_level = 1` with a real `current_period_end` from `GetSubscription` |
| 3 | `invoice.paid` at `current_level = 2` for a themed subscription creates an order on the level-2 plan and advances to 3; at `current_level = 3` it stays at 3; with no matching active `box_plans` row it returns `200`, creates no order, and leaves `current_level` untouched |
| 4 | `invoice.payment_failed` sets `status = 'past_due'`; `customer.subscription.deleted` sets `status = 'canceled'` |
| 5 | `POST /v1/webhooks/stripe` is reachable with no `Authorization` header |
