---
status: done
---

<!-- Fill or omit these sections; never add, rename, or reorder one. -->

# Instruction: Shop without Hydrogen, with Stripe Checkout

## Architecture projection

> Tree of the final files. ✅ create · ✏️ modify · ❌ delete

```txt
code/www-shop/
├── package.json, package-lock.json, vite.config.ts, env.d.ts, tsconfig.json   ✏️ drop @shopify/*, hydrogen vite plugin, codegen script
├── .graphqlrc.ts, .npmrc, storefrontapi.generated.d.ts, customer-accountapi.generated.d.ts   ❌
├── README.md, CHANGELOG.md, guides/                ✏️ or ❌ Hydrogen template docs
└── app/
    ├── routes.ts                                   ✏️ flatRoutes only, no hydrogenRoutes
    ├── entry.client.tsx, entry.server.tsx          ✏️ CSP without Shopify origins
    ├── root.tsx                                    ✏️ no cart, customer account or Storefront loaders
    ├── lib/context.ts, session.ts, handle-request.ts, fragments.ts, menu.ts, variants.ts, search.ts, orderFilters.ts   ❌ or ✏️ reduced to plain env and session needs
    ├── lib/checkout.ts                             ✅ POST /v1/checkout/session, redirect to Stripe URL
    ├── components/Cart*.tsx, AddToCartButton.tsx, ProductForm.tsx, ProductImage.tsx, ProductItem.tsx, ProductPrice.tsx, SearchResults*.tsx, PaginatedResourceSection.tsx, MockShopNotice.tsx   ❌
    ├── components/Header.tsx, Footer.tsx, SubscriptionOfferPage.tsx   ✏️ static menus, checkout CTA when an offer is purchasable
    ├── lib/subscriptionOffers.ts                   ✏️ future.* Shopify fields removed
    ├── graphql/                                    ❌
    └── routes/
        ├── account*.tsx, cart*.tsx, products.$handle.tsx, collections._index.tsx, collections.$handle.tsx,
        │   search.tsx, blogs*.tsx, discount.$code.tsx, pages.$handle.tsx   ❌
        ├── policies.$handle.tsx, policies._index.tsx   ✏️ local static content
        └── [robots.txt].tsx                         ✏️ drop Shopify routes
```

## User Journey

```mermaid
flowchart TD
  A[Visitor opens an offer page] --> B{Plan purchasable via API?}
  B -->|yes| C[Clicks CTA, POST /v1/checkout/session]
  C --> D[Redirect to Stripe Checkout]
  D --> E[commande-succes or commande-annulee]
  B -->|no| F[Préviens-moi form]
```

## Test Scope

```mermaid
---
title: Test scope
---
journey
  section Setup
    Install deps without @shopify packages and start the dev server => site boots: 5: cli
  section Happy path
    Open /, /abonnements, 3 offer pages, /collections/all, /me-prevenir => render without Storefront data: 5: browser
    Click the checkout CTA on a purchasable plan => redirected to a Stripe Checkout URL: 5: browser
  section Edge case - removed routes
    Open /cart, /products/x, /account => 404 page, no crash: 1: browser
  section Edge case - API down
    Plans endpoint unreachable => offer pages fall back to Préviens-moi: 1: browser
```

## Tasks to do

### `1)` Checkout wiring

> The shop can actually sell through Stripe.

1. Add `lib/checkout.ts` calling the public checkout endpoint and redirecting.
2. Use it in `SubscriptionOfferPage` and the box cards when a plan has a Stripe price; keep the notify CTA otherwise.

### `2)` Prune Shopify routes and data

> Remove what has no replacement data source.

1. Delete the routes, components, graphql files and libs listed above.
2. Make header and footer menus static only.
3. Move policies to local static content; text stays owed by the team.

### `3)` Remove Hydrogen

> Plain React Router 7 on Vercel.

1. Replace `hydrogenRoutes`, the vite plugin and Hydrogen context with plain equivalents.
2. Remove `@shopify/*` dependencies and the codegen script, regenerate the lockfile.
3. Clean CSP origins and env typings.

## Test acceptance criteria

| Task | Acceptance criteria                                                                          |
| ---- | -------------------------------------------------------------------------------------------- |
| 1    | A purchasable plan sends the visitor to a Stripe Checkout URL; a non purchasable one shows the notify CTA |
| 2    | Removed routes return the 404 page; header and footer menus render without any Storefront call |
| 3    | `grep -ri "shopify\|hydrogen" code/www-shop --exclude-dir=node_modules` is empty; `npm run typecheck`, `lint`, `build` pass |
