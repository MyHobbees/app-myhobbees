---
status: done
---

# Instruction: Checkout session route (one-off + subscription)

## Architecture projection

> Tree of the final files. ✅ create · ✏️ modify · ❌ delete

```txt
code/api/
├── internal/
│   └── routes/
│       ├── checkout.go       ✅ POST /v1/checkout/session
│       └── checkout_test.go  ✅ body validation + httptest.Server-mocked Stripe
├── internal/app/app.go        ✏️ mount POST /v1/checkout/session in the public section
├── .env.example                ✏️ add WWW_SHOP_BASE_URL
└── .env                         ✏️ add WWW_SHOP_BASE_URL=http://localhost:3000 (www-shop's local dev port)
```

## User Journey

```mermaid
flowchart TD
  A[Visitor clicks Acheter / S'abonner on www-shop] --> B[POST /v1/checkout/session]
  B --> C{type}
  C -- one_off --> D[SELECT stripe_price_id FROM box_plans WHERE id=$1 AND active]
  D -- not found/inactive --> E[404]
  D -- found --> F[Build form: mode=payment, line_items, metadata box_plan_id, customer_creation=always, automatic_tax]
  C -- subscription --> G[SELECT stripe_price_id FROM subscription_plans WHERE active LIMIT 1]
  G -- none configured --> E
  G -- found --> H[Build form: mode=subscription, line_items, metadata theme if present, automatic_tax]
  F --> I[stripe.CreateCheckoutSession]
  H --> I
  I -- Stripe error --> J[502]
  I -- ok --> K[200 ok url]
  K --> L[Browser redirects to Stripe-hosted Checkout]
```

## Test Scope

```mermaid
---
title: Test scope
---
journey
  section Setup
    Insert one active box_plan and one active subscription_plan row with real sandbox Stripe price ids => fixture ready: 5: cli
  section Happy path
    POST {type: one_off, box_plan_id} => 200 with a checkout.stripe.com url, mode=payment sent to Stripe: 5: api
    POST {type: subscription, theme: crochet} => 200 with a checkout.stripe.com url, mode=subscription and metadata[theme]=crochet sent to Stripe: 5: api
  section Edge case - unknown box_plan_id
    POST {type: one_off, box_plan_id: 999999} => 404, no Stripe call made: 1: api
  section Edge case - missing type
    POST {} => 400, no Stripe call made: 1: api
  section Edge case - inactive plan
    box_plan.active=false => 404 identical to not-found, no Stripe call made: 1: api
  section Teardown
    Delete the fixture rows => baseline restored: 5: cli
```

## Tasks to do

### `1)` Seed one real Stripe test Product/Price per plan kind — done

> #24/#25 (catalogue CRUD + auto-sync) don't exist yet; this ticket needs *some* row to check out against. Seeded by hand against the already-authenticated sandbox (`MyHobbees sandbox`, `acct_1UdCyfRy3WT20wDP`), once.

Real sandbox ids created (originally, under the Stripe CLI's own OAuth session account, `acct_1UdCyfRy3WT20wDP` "MyHobbees sandbox"):

| Kind | Product | Price |
| --- | --- | --- |
| Box plan (one-time) | `prod_VepvfENfLu7LHk` | `price_1UdWGERy3WT20wDP934qljOu` |
| Subscription plan (recurring, monthly) | `prod_Vepwi3M9gHMcHn` | `price_1UdWGGRy3WT20wDPSrYqorNd` |

**Corrected in phase 4's live pass**: the real `STRIPE_SECRET_KEY` the team supplied belongs to a *different* sandbox, `acct_1UdVNdRtRVDAjZrl` ("MyHobbees") — the account the CLI happened to be logged into was never the one meant for this key. The ids above 404'd against it (`No such price`). Re-created under the correct account and updated in Postgres; current, actually-in-use ids:

| Kind | Product | Price |
| --- | --- | --- |
| Box plan (one-time) | `prod_VeqJ089QDNj27d` | `price_1UdWcnRtRVDAjZrlWxA8pfEn` |
| Subscription plan (recurring, monthly) | `prod_VeqJ9pOaptGswV` | `price_1UdWcoRtRVDAjZrlJrQqIXS8` |

Migrations 004-009 were committed to the repo (GitHub #23) but had never been applied to the local dev Postgres — applied by hand (`psql -h localhost -p 5433 -U myhobbees -d myhobbees_loc -f code/database/migrations/00N_*.sql` for N=4..9) before seeding, since `box_plans`/`subscription_plans` didn't exist yet.

Local Postgres rows inserted:
```sql
INSERT INTO box_plans (theme, level, name, slug, price_cents, stripe_product_id, stripe_price_id)
VALUES ('crochet', 1, 'Box crochet niveau 1', 'crochet-1', 2900, 'prod_VepvfENfLu7LHk', 'price_1UdWGERy3WT20wDP934qljOu');
-- id = 1

INSERT INTO subscription_plans (name, frequency, price_cents, stripe_product_id, stripe_price_id)
VALUES ('Abonnement mensuel', 'monthly', 2900, 'prod_Vepwi3M9gHMcHn', 'price_1UdWGGRy3WT20wDPSrYqorNd');
-- id = 1
```

This is throwaway dev-sandbox data, not a migration — not committed as SQL.

> Deviation from the Test Scope journey below: the two Happy path rows (an actual Stripe session getting created) aren't covered by `go test`, matching this repo's own precedent — `internal/routes/shopify.go` has zero route-level tests for its `shopify.FromEnv()`-calling handlers either, since there's no dependency-injection seam for the external client and adding one wasn't part of this plan's scope. `checkout_test.go` covers every validation/DB-lookup path (400s, 404s, the 409 "not configured" path) without ever reaching the network; the real Stripe-hitting happy path is verified live in phase 4.

### `2)` `POST /v1/checkout/session`

1. `code/api/internal/routes/checkout.go`, package `routes`:
   - `type checkoutBody struct { Type string \`json:"type"\`; BoxPlanID *int64 \`json:"box_plan_id,omitempty"\`; Theme *string \`json:"theme,omitempty"\` }`
   - validate: `Type` ∈ {`one_off`, `subscription`}; `one_off` requires `BoxPlanID`; `subscription`'s `Theme`, if present, ∈ {`crochet`,`tricot`,`broderie`,`macrame`} (same set as the `box_plans.theme` CHECK) — anything else is `400`
   - `func CreateCheckoutSession(w http.ResponseWriter, req *http.Request)`:
     - decode body, reject invalid per above
     - `client, ok := stripeClientOrError(w)` (mirrors `shopifyClient` in `shopify.go`: `ErrNotConfigured` → `409`, other errors → `502`)
     - `one_off`: `SELECT stripe_price_id FROM box_plans WHERE id = $1 AND active = true` → no row → `404 "Formule introuvable"`
     - `subscription`: `SELECT stripe_price_id FROM subscription_plans WHERE active = true LIMIT 1` → no row → `404 "Abonnement indisponible"`
     - build `url.Values` form:
       - common: `mode`, `line_items[0][price]`, `line_items[0][quantity]=1`, `success_url` = `${WWW_SHOP_BASE_URL}/commande-succes?session_id={CHECKOUT_SESSION_ID}`, `cancel_url` = `${WWW_SHOP_BASE_URL}/commande-annulee`, `automatic_tax[enabled]=true`
       - `one_off` only: `mode=payment`, `customer_creation=always`, `metadata[box_plan_id]=<id>`
       - `subscription` only: `mode=subscription`, and `metadata[theme]=<theme>` only when `Theme` is present (omit the key entirely for découverte, matching #27: "NULL if découverte", not an empty string)
     - call `client.CreateCheckoutSession(req.Context(), form)`; Stripe error → `502`
     - `httpjson.OK(w, http.StatusOK, map[string]string{"url": session.URL})`
   - `func stripeClientOrError(w http.ResponseWriter) (*stripe.Client, bool)`: same shape as `shopifyClient` in `shopify.go`

### `3)` Mount and env

1. `internal/app/app.go`: inside the public section comment block (next to `CreateLead`/`ConsumeCredentialShare`), add `r.Post("/checkout/session", routes.CreateCheckoutSession)` with a one-line comment explaining why it bypasses auth (a visitor who isn't logged in must be able to buy)
2. `.env.example` / `.env`: add `WWW_SHOP_BASE_URL=http://localhost:3000`

## Test acceptance criteria

| Task | Acceptance criteria |
| ---- | -------------------- |
| 1 | `box_plans`/`subscription_plans` each have one `active = true` row whose `stripe_price_id` resolves on the Stripe sandbox (`stripe prices retrieve <id>` succeeds) |
| 2 | Each case in the Test Scope journey holds; in particular the `one_off` request never sets `metadata[theme]` and the `subscription` request never sets `customer_creation` (Stripe rejects that param outside `payment`/`setup` mode) |
| 3 | `POST /v1/checkout/session` is reachable with no `Authorization` header; every other existing route's auth behavior is unchanged |
