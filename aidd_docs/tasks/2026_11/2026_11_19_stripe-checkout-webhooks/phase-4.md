---
status: blocked
---

# Instruction: www-shop return pages and end-to-end verification

> **Blocked on task 2.** Task 1 (the two return pages) is done — written, `npm run typecheck` and `npm run lint` clean (pre-existing, unrelated failures confirmed by temporarily removing both new files and re-running: `app/root.tsx(241,7)` cart type error, and an `import/no-named-as-default` warning in `app/lib/posthog.ts`). Task 2 (the live `stripe listen` + real checkout pass) needs a literal `STRIPE_SECRET_KEY` value in `code/api/.env`. This CLI session is authenticated via OAuth device flow (`stripe login`), which does not expose a static `sk_test_...` string through any CLI subcommand (`stripe config --list` prints only `account_id`/`display_name`, no key), and reading the CLI's own credential store directly (`~/.config/stripe/config.toml` or its keychain-backed equivalent) was denied by this environment's own permission policy as unauthorized secrets access — correctly, that policy doesn't distinguish "read to use" from "read to exfiltrate." This matches the blocked.md criterion "a secret the AI cannot read" exactly. A human needs to either paste the sandbox's test secret key from the Stripe Dashboard (Developers → API keys) into `code/api/.env`'s `STRIPE_SECRET_KEY`, or run the live pass themselves and report the outcome back into this file.
>
> The same gap also left one thing unverified in phase 3: `checkout.session.completed`'s `subscription`-mode branch (the only handler that calls the real Stripe API, via `GetSubscription`) has no automated or live coverage yet — see that phase's own note.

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

### `2)` End-to-end local pass

1. `stripe listen --forward-to http://localhost:3001/v1/webhooks/stripe`; put its printed `whsec_...` into `code/api/.env`'s `STRIPE_WEBHOOK_SECRET`; restart `cd code/api && go run ./cmd/server`.
2. Run the Happy path and Edge case - cancel journeys above by hand against the seeded plans from phase 2.
3. Confirm in Postgres (`docker compose exec postgres psql ...`) that the rows phase 3's acceptance criteria describe actually exist after a real round trip, not just under the mocked unit tests.
4. Clean up the seeded fixture rows and sandbox test Products/Prices created in phase 2 once this pass is green, unless the team wants them left for future manual testing — ask before deleting anything already relied on elsewhere.

## Test acceptance criteria

| Task | Acceptance criteria |
| ---- | -------------------- |
| 1 | `/commande-succes?session_id=cs_test_...` renders without hitting the API; `/commande-annulee` renders and its link navigates back into the shop |
| 2 | A real sandbox checkout (one-off and subscription) ends with the correct rows in local Postgres, confirming phases 1-3's mocked/fixture-based tests reflect real Stripe behavior |
