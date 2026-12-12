---
status: done
---

<!-- Fill or omit these sections; never add, rename, or reorder one. -->

# Instruction: API replacements for Shopify orders, customers, analytics and shipping

## Architecture projection

> Tree of the final files. ✅ create · ✏️ modify · ❌ delete

```txt
code/
├── database/migrations/
│   └── 0NN_add_orders_amount.sql          ✅ amount_cents, currency on orders
└── api/internal/
    ├── easypost/
    │   ├── client.go                      ✅ create shipment, buy rate, tracking
    │   └── client_test.go                 ✅
    ├── routes/
    │   ├── orders.go                      ✅ list, detail, create label, mark shipped
    │   ├── customers.go                   ✅ list, detail from customers table
    │   ├── analytics.go                   ✏️ orders/revenue overview from the DB
    │   └── stripe_webhooks.go             ✏️ persist amount on order creation
    └── app/app.go                         ✏️ mount /orders, /customers (kept next to /shopify until phase 4)
```

## User Journey

```mermaid
flowchart TD
  A[Admin opens an order] --> B[GET /v1/orders/id from DB]
  B --> C[Admin clicks create label]
  C --> D[POST /v1/orders/id/label buys EasyPost rate]
  D --> E[label_url, tracking_code, shipped_at stored]
```

## Test Scope

```mermaid
---
title: Test scope
---
journey
  section Setup
    Seed a paid order row with a customer => order readable: 5: api
  section Happy path
    GET /v1/orders => seeded order listed with amount: 5: api
    POST /v1/orders/id/label with a stubbed EasyPost => label_url and tracking_code stored: 5: api
    GET /v1/customers/id => customer with their orders: 5: api
  section Edge case - EasyPost failure
    EasyPost returns an error => POST label => 502 generic message, order unchanged: 1: api
  section Edge case - unauthenticated
    No bearer token => GET /v1/orders => 401: 1: api
```

## Tasks to do

### `1)` Order amount

> Revenue can be computed without Shopify.

1. Add a migration for `amount_cents` and `currency` on `orders`.
2. Fill them in the Stripe webhook handler from the paid session or invoice.

### `2)` EasyPost client

> Labels and tracking come from EasyPost.

1. Mirror `internal/stripe/client.go` (plain HTTP, no SDK, key from `EASYPOST_API_KEY`).
2. Expose create shipment, buy lowest rate, read tracking.

### `3)` Orders, customers, analytics routes

> Same data the back-office showed, read from Postgres.

1. Orders: list, detail, `POST /{id}/label`, `POST /{id}/shipped`.
2. Customers: list, detail with orders.
3. Analytics: orders and revenue per day, same JSON shape as today so the dashboard needs minimal change.
4. Mount under the existing auth group.

## Test acceptance criteria

| Task | Acceptance criteria                                                                    |
| ---- | -------------------------------------------------------------------------------------- |
| 1    | A paid webhook event stores amount and currency on the order                           |
| 2    | With the HTTP layer stubbed, a label purchase returns a label URL and tracking code    |
| 3    | The three route groups answer from the DB and reject unauthenticated calls; `go test ./...` passes |
