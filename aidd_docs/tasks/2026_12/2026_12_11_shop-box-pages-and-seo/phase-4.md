---
status: done
---

<!-- Fill or omit these sections; never add, rename, or reorder one. -->

# Instruction: Home, footer clean-up and text fixes

## Architecture projection

> Tree of the final files. ✅ create · ✏️ modify · ❌ delete

```txt
code/www-shop/app/
├── components/
│   ├── Footer.tsx                 ✏️ drop newsletter band + app download, keep Instagram only, "box" plural
│   └── Header.tsx                 ✏️ "Nos box", CTA label
├── routes/
│   ├── _index.tsx                 ✏️ hero image box-surprise.webp, CTA label, activities + prices, drop app promo
│   ├── abonnements.tsx            ✏️ "box" plural
│   └── qui-sommes-nous.tsx        ✏️ typo fix
└── styles/app.css                 ✏️ remove dead newsletter/app styles, add activities block
```

## User Journey

```mermaid
flowchart TD
  A[Visitor opens /] --> B[Sees box-surprise hero, Comment ça marche, 3 activities with planned prices]
  B --> C[Footer has no newsletter and no Télécharger l'app]
  C --> D[All CTAs read Préviens-moi à l'ouverture]
```

## Test Scope

```mermaid
---
title: Test scope
---
journey
  section Setup
    Start the dev server => home reachable: 5: cli
  section Happy path
    Open / => hero image is box-surprise.webp, hero CTA reads Préviens-moi à l'ouverture: 5: browser
    Scroll => section shows Crochet, Couture, Peinture and the 30 € / 35 € / 10 € tarifs prévisionnels: 5: browser
    Scroll to the footer => no newsletter form, no "Télécharger l'app", no Pinterest or Facebook icon: 5: browser
    Open /qui-sommes-nous => text reads "pas besoin d'être parfait": 5: browser
  section Edge case - plural wording
    Search visible UI text in header, footer, home, /abonnements, /collections/all => no "boxes": 1: cli
  section Edge case - Instagram without URL
    Footer Instagram icon => stays disabled, no dead link: 1: browser
```

## Tasks to do

### `1)` Home

> The home shows the real box and the offer range.

1. Hero image `box-surprise.webp` (alt describing the green box), hero CTA uses the shared label.
2. Add a section "Choisis ton activité" with the 3 activities and the 3 planned prices, each linking to `/me-prevenir` with the matching query (`activity` or `offer`).
3. Remove `AppPromoSection` (its only action is the dead "Télécharger l'app").

### `2)` Footer clean-up

> No control that does nothing.

1. Remove the newsletter section and the "Télécharger l'application" section; keep the socials list.
2. Remove Pinterest and Facebook; keep Instagram disabled (URL blocked, see plan).
3. Remove now-unused CSS and the `app_click` capture imports; Header CTA uses the shared label.

### `3)` Text fixes

> Copy matches the requested wording.

1. `qui-sommes-nous.tsx`: `par besoin d'être parfait` → `pas besoin d'être parfait`.
2. Visible "boxes" → "box" in `Header.tsx`, `Footer.tsx`, `abonnements.tsx`, `collections.all.tsx` (leave identifiers, ids, slugs and the BOXES constant names untouched).

## Test acceptance criteria

| Task | Acceptance criteria                                                                                  |
| ---- | ---------------------------------------------------------------------------------------------------- |
| 1    | Home hero shows `box-surprise.webp`; activities block lists 3 activities with 30 €, 35 €, 10 € prévisionnels; no "Télécharger l'app" |
| 2    | Footer has no form or disabled-forever control other than the Instagram icon; no unused CSS selector for removed blocks |
| 3    | Grep of visible strings finds no "boxes" and no "par besoin"; `npm run typecheck`, `npm run lint`, `npm run build` pass |
