---
objective: "www-shop shows what a box contains and why to sign up (box pages, Nos box cards, Me prévenir privacy line), emits correct site-wide SEO (site name, og:image, static sitemap, home title), and drops dead or misleading UI, all code-only; non-code items stay listed as blocked."
status: done
---

<!-- Fill or omit these sections; never add, rename, or reorder one. -->

# Plan: Box pages, Nos box cards and SEO fixes for www-shop

## Overview

| Field      | Value                                                                                                                                       |
| ---------- | ------------------------------------------------------------------------------------------------------------------------------------------- |
| **Goal**   | Pre-launch conversion and SEO pass on `code/www-shop`: richer offer pages, photo cards, one CTA label, CNIL line, sitemap, og tags, text fixes. |
| **Source** | Text (user task list, pasted in the `/aidd-orchestrator:01-sdlc` request, 2026-12-11) plus 4 generated images in `~/Downloads/Gemini_Generated_Image_*.jpeg` |

## Phases

| #   | Phase                                                         | File                         |
| --- | ------------------------------------------------------------- | ---------------------------- |
| 1   | Images, site-wide SEO (site name, og:image, sitemap, home title) | [`phase-1.md`](./phase-1.md) |
| 2   | Offer pages (hero, how it works, included, examples, price, CTA) | [`phase-2.md`](./phase-2.md) |
| 3   | Nos box cards and Me prévenir form                            | [`phase-3.md`](./phase-3.md) |
| 4   | Home, footer clean-up and text fixes                          | [`phase-4.md`](./phase-4.md) |

## Resources

| Source                                                                 | Verified                                                              |
| ---------------------------------------------------------------------- | --------------------------------------------------------------------- |
| In-repo: `code/www-shop/app/lib/seo.ts`, `root.tsx`, `routes/*.tsx`    | `og:image`, `og:site_name` and JSON-LD name are built in one place each |
| In-repo: `cwebp` and `sips` installed (`/opt/homebrew/bin/cwebp`, `/usr/bin/sips`) | WebP conversion and 1200x630 crop need no new dependency      |

## Decisions

| Decision | Why |
| -------- | --- |
| Replace Hydrogen `getSitemap` (`sitemap.xml` + `sitemap.$type.$page[.xml]`) by one static `sitemap.xml` route | The store is a mock/staging Shopify shop; the generated sitemap lists test products, `/blogs/news` and `/collections/frontpage`. Pre-launch the public pages are a known fixed list. Revisit when real products exist. |
| Brand name hardcoded to `My Hobbees` in JSON-LD and `og:site_name` instead of `shop.name` from Shopify | `shop.name` is `staging` until the Shopify store is renamed (non-code item); hardcoding makes the site correct regardless. |
| Share image `partage-myhobbees.jpg` in `code/www-shop/public/` with an absolute URL built from `canonicalUrl` origin | `og:image` must be an absolute, stable URL; Vite-hashed assets in `app/assets` are not stable. |
| Offer price shown from a new `estimatedPrice` field, not the real `price` field | `price` switches the page to the "real price" rendering and PostHog `price` property; the 30/35/10 € figures are provisional and must stay labelled "tarif prévisionnel". Single source replaces `OFFER_PRICES` in `me-prevenir.tsx`. |
| One shared CTA label constant `Préviens-moi à l'ouverture` | Task asks for one label everywhere; a constant prevents drift. |
| Blocked, not built (need the team): Shopify unpublish of 12 test box + 29 € subscription, Shopify store rename, real legal info in `/policies` (`[Raison sociale]`, `[SIRET]`, `[Adresse]`), CGV / livraison / remboursement content (404), `/pages/contact` content (email or form), Instagram URL, Search Console submission, couture and peinture photos, per-box `durée` texts, privacy-policy text | These are Shopify admin actions, legal facts or content the team owns; inventing them is not allowed. Code leaves hooks: Instagram icon stays disabled until a URL exists, card `durée` renders only when provided, privacy link targets `/policies/privacy-policy`. |
