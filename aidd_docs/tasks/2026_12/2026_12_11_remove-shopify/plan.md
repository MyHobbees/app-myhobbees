---
objective: "No Shopify code, dependency, secret, route, text or doc remains in the repo, and orders, catalog, customers and shipping run on Stripe, the Postgres schema and EasyPost."
status: implemented
---

# Plan: Remove Shopify from the whole project

## Overview

| Field      | Value                                                                                                                       |
| ---------- | --------------------------------------------------------------------------------------------------------------------------- |
| **Goal**   | Replace every Shopify usage with Stripe (payment, subscriptions), Postgres (orders, customers, plans) and EasyPost (labels, tracking), then delete Shopify |
| **Source** | User request "retire tout ce qui fait référence à Shopify, on utilise Stripe et EasyPost", scope confirmed: whole project   |

## Gap analysis

| Shopify usage                                              | Already replaced by                                                    | Missing                                                                                  | Phase |
| ---------------------------------------------------------- | ---------------------------------------------------------------------- | ---------------------------------------------------------------------------------------- | ----- |
| Catalog (products, collections, `products.$handle`)        | `box_plans`, `subscription_plans` tables, `GET /v1/*-plans/public`, `app/lib/plans.ts`, `boxes.ts` | Nothing for display; `/products`, `/collections/$handle` have no replacement and are dropped | 3     |
| Cart (`cart.tsx`, `CartMain`, `AddToCartButton`, selling plans) | `POST /v1/checkout/session` (Stripe Checkout), `commande-succes`, `commande-annulee`                | Shop never calls `/v1/checkout/session`: no buy button wired                             | 3     |
| Orders (`/v1/shopify/orders`, order detail)                | `orders` table (migration 008) written by `stripe_webhooks.go`           | List/detail endpoints on the table, back-office pages repointed                          | 1, 2  |
| Fulfillment (`/orders/{id}/prepare`, `/fulfill`)           | `orders.easypost_shipment_id`, `tracking_*`, `label_url`, `shipped_at` columns, `EASYPOST_API_KEY` in Lambda env | No EasyPost client, no label/tracking endpoint (`grep easypost code/api` is empty)       | 1     |
| Customers (`/v1/shopify/customers`)                        | `customers` table (migration 006)                                       | List/detail endpoints, back-office pages repointed                                       | 1, 2  |
| Analytics (`/v1/shopify/analytics`, dashboard)             | `orders`, `subscriptions` tables                                        | Revenue/orders-per-day queries on the DB (revenue needs a stored amount, see decisions)  | 1, 2  |
| Shopify status page                                        | none needed                                                            | Delete page, route, nav entry, `getShopifyStatus`                                        | 2     |
| Customer accounts (`account.*`, Customer Account API)      | none                                                                   | Product decision: no account area at launch (see decisions)                              | 3     |
| Header/footer menus (`lib/menu.ts`, Storefront `HEADER_QUERY`) | static fallbacks already exist in `Footer.tsx`                       | Make the static menu the only source                                                     | 3     |
| Policies, `pages.$handle`, blogs, search, sitemap/robots   | local sitemap already static; policies are Shopify pages                | Local policy content (team text, still blocked) or keep stub pages                       | 3     |
| Seeded products / test store, `SHOPIFY_*` env and secrets  | n/a                                                                    | Terraform vars, `terraform.py`, `ci-cd.yml`, env examples, GitHub secrets                | 4     |
| Hydrogen runtime (`@shopify/hydrogen`, vite plugin, codegen, `.graphqlrc`, CSP, session) | plain React Router 7 + `@vercel/react-router`          | Swap the framework adapter, regenerate types                                             | 3     |
| Docs and memory                                            | n/a                                                                    | Rewrite `aidd_docs/memory/*` mentions                                                    | 5     |

## Phases

| #   | Phase                                                   | File                         |
| --- | ------------------------------------------------------- | ---------------------------- |
| 1   | API: DB-backed orders, customers, analytics, EasyPost    | [`phase-1.md`](./phase-1.md) |
| 2   | Back-office: repoint to the new endpoints               | [`phase-2.md`](./phase-2.md) |
| 3   | Shop: drop Hydrogen, wire Stripe Checkout, prune routes | [`phase-3.md`](./phase-3.md) |
| 4   | API, infra and CI: delete Shopify code and secrets      | [`phase-4.md`](./phase-4.md) |
| 5   | Docs and memory cleanup                                 | [`phase-5.md`](./phase-5.md) |

Order matters: 1 before 2 (endpoints exist before pages use them), 1 to 3 before 4 (nothing consumes `/v1/shopify/*` when it is deleted), and phase 4 reaches prd through the dev to main release, so Terraform variables and the Lambda code leave together.

## Resources

| Source                                  | Verified                                                           |
| --------------------------------------- | ------------------------------------------------------------------ |
| https://docs.easypost.com/docs/shipments | To confirm at implementation: create shipment, buy rate, label URL, tracking code |

## Decisions

| Decision                                                              | Why                                                                                               |
| --------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------- |
| No customer account area in the shop after removal                    | Customer Account API is Shopify-only; Stripe customer portal can come later as its own story        |
| Drop `/products`, `/collections/$handle`, cart, search, blogs routes  | Catalog is the local plan pages plus Stripe Checkout; none of these has a replacement data source  |
| Store the paid amount on `orders` (new migration)                     | Analytics revenue and order amounts were read from Shopify; `orders` has no amount column          |
| Policies stay as local static pages with the team's text              | Shopify policy pages disappear with the store; legal text is still owed by the team                |
| Shopify secrets removed from GitHub only after the prd release ships  | Removing them earlier breaks the prd Terraform run that still declares the variables               |
