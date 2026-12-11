---
status: done
---

<!-- Fill or omit these sections; never add, rename, or reorder one. -->

# Instruction: Back-office on the new endpoints

## Architecture projection

> Tree of the final files. ✅ create · ✏️ modify · ❌ delete

```txt
code/www-back-office/src/
├── lib/api.ts                             ✏️ /v1/orders, /v1/customers, /v1/analytics; drop ShopifyStatus
├── router.tsx                             ✏️ remove /shopify route
├── components/layout/app-layout.tsx       ✏️ remove Shopify nav entry
├── components/orders/shopify-status.tsx   ❌ replaced by a neutral order status badge
├── pages/shopify-status.tsx               ❌
├── pages/dashboard.tsx                    ✏️ remove Shopify connectivity card and wording
├── pages/orders.tsx                       ✏️ new wording, status from DB
├── pages/order-detail.tsx                 ✏️ label and tracking actions via EasyPost
├── pages/customers.tsx                    ✏️
├── pages/customer-detail.tsx              ✏️
└── pages/dev-tools.tsx                    ✏️ remove Shopify wording
```

## User Journey

```mermaid
flowchart TD
  A[Admin opens Orders] --> B[List from /v1/orders]
  B --> C[Opens an order]
  C --> D[Creates label, sees tracking link]
```

## Test Scope

```mermaid
---
title: Test scope
---
journey
  section Setup
    Run the API with a seeded order => back-office logged in: 5: browser
  section Happy path
    Open Orders => seeded order listed: 5: browser
    Open the order and create the label => tracking code and label link shown: 5: browser
    Open Dashboard => orders and revenue cards render: 5: browser
  section Edge case - removed page
    Open /shopify => not found page, no Shopify entry in the sidebar: 1: browser
```

## Tasks to do

### `1)` Repoint data layer

> Pages read the DB-backed endpoints.

1. Replace `/v1/shopify/*` calls in `lib/api.ts`; remove `getShopifyStatus` and its type.
2. Adjust page types to the phase 1 payloads.

### `2)` Remove Shopify UI

> No Shopify wording or page remains.

1. Delete the status page, its route and nav entry.
2. Replace the Shopify status badge with an order status badge.
3. Clean dashboard and dev-tools wording.

## Test acceptance criteria

| Task | Acceptance criteria                                                         |
| ---- | --------------------------------------------------------------------------- |
| 1    | Orders, customers and dashboard load from the new endpoints                 |
| 2    | `grep -ri shopify code/www-back-office/src` is empty; `npm run build` and lint pass |
