---
status: done
---

<!-- Fill or omit these sections; never add, rename, or reorder one. -->

# Instruction: Images and site-wide SEO

## Architecture projection

> Tree of the final files. ✅ create · ✏️ modify · ❌ delete

```txt
code/www-shop/
├── app/
│   ├── assets/
│   │   ├── box-crochet-materiel.webp   ✅ 1:1, < 200 Ko
│   │   ├── box-crochet-peluche.webp    ✅ 1:1, < 200 Ko
│   │   ├── box-surprise.webp           ✅ 1:1, < 200 Ko
│   │   ├── box-my-hobbees.webp         ✅ old 2 Mo png converted, < 200 Ko
│   │   └── box-my-hobbees.png          ❌
│   ├── lib/seo.ts                      ✏️ og:site_name, default og:image, brand JSON-LD name
│   ├── root.tsx                        ✏️ pass brand name, default share image into JSON-LD/meta
│   ├── routes/
│   │   ├── [sitemap.xml].tsx           ✏️ static sitemap of public pages
│   │   ├── sitemap.$type.$page[.xml].tsx ❌
│   │   └── _index.tsx                  ✏️ title only
│   └── ...
└── public/
    └── partage-myhobbees.jpg           ✅ 1200x630
```

## User Journey

```mermaid
flowchart TD
  A[Crawler or share preview opens any page] --> B[Head has og:site_name My Hobbees and og:image]
  A --> C[GET /sitemap.xml]
  C --> D[Only the 8 public URLs listed]
```

## Test Scope

```mermaid
---
title: Test scope
---
journey
  section Setup
    Start the dev server => site reachable on localhost: 5: cli
  section Happy path
    GET /sitemap.xml => XML lists /, /collections/all, /abonnements, /abonnements/box-creative, /abonnements/box-app, /abonnements/app-only, /qui-sommes-nous, /me-prevenir with the canonical origin: 5: api
    GET /sitemap.xml => no /products, /blogs/news, /collections/frontpage entries: 5: api
    GET / => head has og:site_name My Hobbees, og:image absolute URL ending partage-myhobbees.jpg, title Box créative surprise, loisirs créatifs | My Hobbees: 5: api
    GET / => JSON-LD WebSite and Organization name is My Hobbees: 5: api
  section Edge case - route removed
    GET /sitemap/products/1.xml => request => 404 page, not a server error: 1: api
```

## Tasks to do

### `1)` Convert images

> The 4 delivered images and the old 2 Mo box photo are web-sized and named per the task.

1. Map sources from `~/Downloads/Gemini_Generated_Image_*.jpeg`: `e2a39…` → `box-crochet-materiel`, `y4yluv…_1` → `box-crochet-peluche`, `wx85ix…` → `box-surprise`, `3ur2a5…` → `partage-myhobbees` (crop 16:9 to 1200x630).
2. Convert square images to WebP with `cwebp` (resize to at most 1000 px side, quality adjusted until each file is under 200 Ko); write them to `app/assets/`.
3. Write the share image as JPEG 1200x630 in `public/`, under 300 Ko.
4. Convert `app/assets/box-my-hobbees.png` to `box-my-hobbees.webp` under 200 Ko, update its imports (`subscriptionOffers.ts` for `app-only`), delete the png.

### `2)` Site name, og:image, JSON-LD

> Every page carries the brand name and a share image.

1. `buildOpenGraphTags`: always add `og:site_name` = `My Hobbees`; default `image` to the absolute share image URL when none is passed (and switch `twitter:card` to `summary_large_image`).
2. Make the default image URL derive from `canonicalUrl`'s origin (same `PUBLIC_SITE_URL` pinning as canonical).
3. `organizationJsonLd`: use `My Hobbees` as `name` for Organization and WebSite instead of `shop.name`; `root.tsx` stops passing `shop.name`.
4. Keep every route's existing `buildOpenGraphTags` call working without edits (default carries the image).

### `3)` Static sitemap and home title

> The sitemap lists exactly the public pages; the home title targets the search query.

1. Replace the `[sitemap.xml].tsx` loader by a static XML response (urlset, absolute URLs from `canonicalUrl`), cache header kept.
2. Delete `sitemap.$type.$page[.xml].tsx`.
3. `_index.tsx`: `TITLE = 'Box créative surprise, loisirs créatifs | My Hobbees'` (meta and og share it).
4. `robots.txt` keeps its `Sitemap:` line unchanged.

## Test acceptance criteria

| Task | Acceptance criteria                                                                                   |
| ---- | ----------------------------------------------------------------------------------------------------- |
| 1    | Every new `.webp` is under 200 Ko, the jpg is exactly 1200x630, no png of 2 Mo remains                |
| 2    | `curl /` shows `og:site_name`, an absolute `og:image`, `twitter:card=summary_large_image`, JSON-LD name `My Hobbees` |
| 3    | `/sitemap.xml` lists the 8 public URLs only; `npm run typecheck`, `npm run lint`, `npm run build` pass |
