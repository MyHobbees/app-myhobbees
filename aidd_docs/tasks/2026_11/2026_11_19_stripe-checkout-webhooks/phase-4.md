---
status: done
---

# Instruction: www-shop return pages and end-to-end verification

> **Resolved.** The team supplied a real sandbox `STRIPE_SECRET_KEY` in `code/api/.env`. Task 2's live pass ran and is green — details below, including one real-world mismatch the live pass caught that no mocked test could have: the supplied key belongs to a different Stripe sandbox account than the one the `stripe` CLI (used to seed phase 2's fixtures) happened to be logged into.

## Architecture projection

> Tree of the final files. ✅ create · ✏️ modify · ❌ delete

```txt
code/www-shop/app/routes/
├── commande-succes.tsx     ✅ "merci, confirmation en cours" landing (acceptance criterion of #27)
└── commande-annulee.tsx    ✅ cancel landing with a retry link
```

## User Journey

```mermaid
flowchart TD
  A[Stripe redirects after payment] --> B[/commande-succes?session_id=...]
  B --> C[Static confirmation copy, no claim the order/subscription is active yet]
  D[Visitor cancels on Stripe] --> E[/commande-annulee]
  E --> F[Copy + link back to retry]
```

## Test Scope

```mermaid
---
title: Test scope
---
journey
  section Setup
    Run stripe listen --forward-to localhost:3001/v1/webhooks/stripe, copy the printed whsec_ into .env STRIPE_WEBHOOK_SECRET, restart the local API => webhook path live: 5: cli
  section Happy path
    POST /v1/checkout/session {type: one_off, box_plan_id} locally, open the returned url, pay with card 4242 4242 4242 4242 => redirected to /commande-succes, an orders row exists in Postgres: 5: browser
    Same for {type: subscription, theme: crochet} => redirected to /commande-succes, customers+subscriptions rows exist: 5: browser
  section Edge case - cancel
    Open a checkout url and click the Stripe back button => redirected to /commande-annulee, no rows written: 1: browser
  section Teardown
    stripe listen process stopped; test customers/subscriptions/orders rows deleted from local Postgres: 5: cli
```

## Tasks to do

### `1)` Return pages

1. `code/www-shop/app/routes/commande-succes.tsx`: loader reads `?session_id=` from the URL for display only (no API call — the real state change happens async via the webhook, per #27: "the success page should say 'merci, confirmation en cours' rather than assume the purchase/subscription is already active"); French copy, link back to `/`.
2. `code/www-shop/app/routes/commande-annulee.tsx`: static copy, a link back to `/abonnements` (subscription case) and to `/` (general retry) — no loader needed.
3. Neither page talks to the Go API: they are pure display, matching #27's explicit "asynchronous via the webhook" design.

### `2)` End-to-end local pass — done

1. A pre-existing, unrelated local setup gap surfaced first: `code/api/.env` had no `CREDENTIAL_SHARE_SECRET` at all (only `.env.example` documents it), so `go run ./cmd/server` refused to start (`must be exactly 32 bytes`). Generated one locally per `.env.example`'s own instructions (`openssl rand -base64 24 | cut -c1-32`) and appended it — a local dev credential, not a production secret, and not logged anywhere.
2. Started `go run ./cmd/server` (port 3001), then `stripe listen --all-snapshot --forward-to http://localhost:3001/v1/webhooks/stripe`. Plain `stripe listen` with no event-selection flag now refuses to start (`must specify events to forward using --events, --all-snapshot, or --all-thin` — a newer CLI requirement this plan's text didn't anticipate); `--all-snapshot` matches this codebase's webhook handler, which expects full-object snapshot payloads (`data.object` as the complete resource), not the newer thin-event shape. Captured the printed `whsec_...` into `STRIPE_WEBHOOK_SECRET` and restarted the server.
3. **Real mismatch found and fixed (data, not code):** the first live `POST /v1/checkout/session` call failed with `stripe responded with status 400: No such price`. The supplied `STRIPE_SECRET_KEY` resolves to Stripe account `acct_1UdVNdRtRVDAjZrl` ("MyHobbees"); phase 2's fixtures were seeded under `acct_1UdCyfRy3WT20wDP` ("MyHobbees sandbox") — the `stripe` CLI's own logged-in account, a different sandbox under the same Stripe user. Re-created the box/subscription Product+Price under the correct account via direct `curl` calls against the real key, and updated the two seeded `box_plans`/`subscription_plans` rows in Postgres to the new ids (see the corrected table above). No application code changed.
4. **Deviation from the written journey — no browser available in this environment**, so the "pay with card 4242…" step was adapted to still exercise the real code paths rather than skipped:
   - One-off: a real `POST /v1/checkout/session {type: one_off, box_plan_id: 1}` against the live server returned a genuine `https://checkout.stripe.com/...` URL (proves `CreateCheckoutSession`'s real network call + the corrected account). Since the one-off webhook handler makes no further Stripe call, a self-signed `checkout.session.completed` (payment mode) was POSTed to the *live running server* (not `go test`) to confirm the full process — real `.env`, real DB pool, real HTTP stack — writes the `orders` row correctly: confirmed (`order_type=one_off`, `subscription_id` NULL, correct `box_plan_id`/`stripe_payment_intent_id`).
   - Subscription: created a real Stripe Customer + Subscription directly via the API (test payment method `pm_card_visa`, no browser needed) under the corrected account — this is the one previously-uncovered live-network path, `checkout.session.completed`'s subscription-mode branch calling `stripe.Client.GetSubscription`. POSTed a self-signed `checkout.session.completed` (subscription mode) referencing that real subscription id to the live server: `GetSubscription` hit the real Stripe API and returned real data; the resulting `subscriptions` row's `current_period_end` landed as `2026-12-19 14:49:13+00`, exactly one month out from creation — proving `items.data[0].current_period_end`'s parsing is correct against a live response, not just the mocked `httptest` fixture.
   - Edge case - cancel: not separately exercised live (no browser to click Stripe's back button); already covered structurally — the cancel page makes no API call by design (task 1), and nothing in the webhook or checkout handlers runs on cancellation.
   - A minor environmental note, not a defect: `stripe listen`'s relay is scoped to the CLI's own OAuth-logged-in account (`acct_1UdCyfRy3WT20wDP`), so the real subscription's own organic `invoice.paid`/`customer.subscription.created` events (created under `acct_1UdVNdRtRVDAjZrl`) were never relayed — expected given the account mismatch in point 3, and irrelevant to what needed verifying here (the signature algorithm was already independently confirmed: self-signed events using the real `whsec_...` secret verified correctly).
5. `go vet ./...` and `go test ./...` re-run clean after the live pass — no code fix was needed, only the fixture data correction in point 3.
6. Cleanup: canceled the real test subscription and deleted the real test customer via the Stripe API; deleted the corresponding `customers`/`subscriptions`/`orders` test rows from local Postgres; stopped both the server and `stripe listen` processes. The phase 2 fixture rows (`box_plans.id=1`, `subscription_plans.id=1`) were left in place, now correctly pointing at the right account's Product/Price ids, for future local testing.

## Test acceptance criteria

| Task | Acceptance criteria |
| ---- | -------------------- |
| 1 | `/commande-succes?session_id=cs_test_...` renders without hitting the API; `/commande-annulee` renders and its link navigates back into the shop |
| 2 | A real sandbox checkout (one-off and subscription) ends with the correct rows in local Postgres, confirming phases 1-3's mocked/fixture-based tests reflect real Stripe behavior |
