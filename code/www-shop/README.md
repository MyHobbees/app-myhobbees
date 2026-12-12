# My Hobbees shop

Public website of My Hobbees: React Router 7 (SSR) deployed on Vercel with `@vercel/react-router`.

## Commands

```bash
npm install
npm run dev        # local dev server
npm run typecheck
npm run lint
npm run build
```

## Environment

Copy `.env.example` to `.env`.

| Variable | Purpose |
| --- | --- |
| `API_BASE_URL` | Base URL of the Go API (plans, leads, Stripe Checkout sessions). Server-only. |
| `CART_COOKIE_SECRET` | Secret signing the `mh_cart` cart cookie. Server-only, set it on stg and prd. |
| `PUBLIC_SITE_URL` | Canonical production host for SEO URLs. |
| `PUBLIC_POSTHOG_KEY`, `PUBLIC_POSTHOG_HOST` | PostHog analytics. |

## Checkout

Purchasable plans come from `GET /v1/box-plans/public` and `GET /v1/subscription-plans/public`. Boxes go through a cookie cart (`/panier`) paid with `{type:"cart", items}`; each offer page posts `{type:"subscription", subscription_plan_id}` to `/checkout`. Both call `POST /v1/checkout/session` and redirect the visitor to Stripe Checkout. With the `checkout_enabled` flag OFF, or without a purchasable plan, pages show the notify form (`/me-prevenir`).
