---
objective: "POST /v1/checkout/session creates a correct one-off or subscription Stripe Checkout Session, and POST /v1/webhooks/stripe processes its resulting events idempotently into customers/subscriptions/orders, end-to-end testable against a Stripe sandbox."
status: in-progress
---

# Plan: Stripe Checkout Session + webhook endpoint

## Overview

| Field      | Value                   |
| ---------- | ----------------------- |
| **Goal**   | Implement GitHub #27 (Checkout Session, one-off + subscription) and #29 (webhook signature + idempotence) together, since #27 is untestable without #29 processing its events |
| **Source** | GitHub issues [#27](https://github.com/MyHobbees/app-myhobbees/issues/27), [#29](https://github.com/MyHobbees/app-myhobbees/issues/29) |

## Phases

| #   | Phase                                      | File                         |
| --- | ------------------------------------------- | ---------------------------- |
| 1   | Stripe client and webhook signature verification | [`phase-1.md`](./phase-1.md) |
| 2   | Checkout session route (one-off + subscription) | [`phase-2.md`](./phase-2.md) |
| 3   | Webhook route and event handlers              | [`phase-3.md`](./phase-3.md) |
| 4   | www-shop return pages and end-to-end verification | [`phase-4.md`](./phase-4.md) |

## Resources

| Source | Verified |
| ------ | -------- |
| `stripe/stripe-go`'s `webhooks.go` (`github.com/stripe/stripe-go`, `master` branch) | Exact signature algorithm: header is `t=<unix>,v1=<hex>[,v1=<hex>...]`; signed string is `"<unix>." + rawBody`; `HMAC-SHA256(secret, signed string)`; compared with `hmac.Equal` (constant-time); default tolerance 300s |
| `docs.stripe.com/api/checkout/sessions/create` | Form-encoded params, no SDK needed: `line_items[0][price]`, `line_items[0][quantity]`, `mode`, `metadata[key]`, `success_url`, `cancel_url`, `automatic_tax[enabled]`; `customer_creation` only settable in `payment`/`setup` mode |
| `docs.stripe.com/api/invoices/object` | The flat `subscription` field is gone from the current Invoice object; the subscription id is at `parent.subscription_details.subscription` |
| `docs.stripe.com/api/subscriptions/object` | No flat `current_period_end` on Subscription; it is per-item at `items.data[0].current_period_end` |

## Decisions

| Decision   | Why   |
| ---------- | ----- |
| Hand-rolled minimal Stripe HTTP client, no `stripe-go` SDK dependency | Mirrors the repo's existing `internal/shopify/client.go` convention (#25's own instruction) and its "no SDK, no silent retry" philosophy; `go.mod` carries no Stripe dependency today |
| Stash `box_plan_id` in Checkout Session `metadata` at creation (one-off), alongside the already-specified `theme` metadata (subscription) | Avoids a second Stripe API call (`GET .../line_items`) inside the webhook handler just to recover which plan was bought; consistent with #27's own metadata precedent for `theme` |
| Force `customer_creation=always` on `mode=payment` sessions only | `customers.stripe_customer_id` is `NOT NULL UNIQUE` (migration 006); Stripe's default for `payment` mode is `if_required`, which can leave a one-off purchase with no Customer at all. `subscription` mode already always creates one and rejects this param. |
| `invoice.paid` handling never calls the Stripe API — box selection and `current_level` update come from the local DB plus the event payload only | Stripe's own operational guidance: return a fast 2xx; this event's own payload plus the `subscriptions` row has everything needed |
| No active box plan at the subscription's required theme/level on `invoice.paid`: log the gap and still return 200, skip order creation | Ticket #29 flags this explicitly as an open edge case to design, not silently skip; returning non-2xx would make Stripe retry forever for a catalogue problem no retry fixes |
