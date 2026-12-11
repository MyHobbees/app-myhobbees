---
status: done
---

<!-- Fill or omit these sections; never add, rename, or reorder one. -->

# Instruction: Nos box cards and Me prévenir form

## Architecture projection

> Tree of the final files. ✅ create · ✏️ modify · ❌ delete

```txt
code/www-shop/app/
├── lib/boxes.ts                   ✏️ optional image, project, duration, level per box
├── routes/
│   ├── collections.all.tsx        ✏️ photo or pictogram, details, per-card CTA, "Nos box"
│   └── me-prevenir.tsx            ✏️ `activity` pre-check, privacy sentence and link, shared price map
└── styles/app.css                 ✏️ card photo, details list, privacy line
```

## User Journey

```mermaid
flowchart TD
  A[Visitor opens /collections/all] --> B[Crochet card shows photo, project, level]
  B --> C[Clicks Préviens-moi on the Crochet card]
  C --> D[/me-prevenir?activity=Crochet with Crochet pre-checked]
  D --> E[Reads email usage line and privacy link, submits]
```

## Test Scope

```mermaid
---
title: Test scope
---
journey
  section Setup
    Start the dev server => pages reachable: 5: cli
  section Happy path
    Open /collections/all => Crochet card shows box-crochet-materiel photo, Couture and Peinture keep pictograms: 5: browser
    Click Préviens-moi on the Couture card => /me-prevenir?activity=Couture opens with Couture checked and the others unchecked: 5: browser
    Read under the submit button => sentence on email usage and a link to the privacy policy are visible: 5: browser
  section Edge case - unknown activity
    Open /me-prevenir?activity=Poterie => no activity pre-checked, no error: 1: browser
  section Edge case - missing details
    Open a card whose box has no duration => no empty "Durée" row is rendered: 1: browser
```

## Wireframe

```txt
┌─────────────────────┐
│ [photo | pictogram] │ 1
│ Box Crochet         │
│ tagline             │ 2
│ Réalisation · Niveau│ 3
│ ✓ included items    │
│ [Préviens-moi]      │ 4
└─────────────────────┘
```

1. Photo for Crochet, pictogram for Couture and Peinture. 2. Title and tagline. 3. Réalisation, durée, niveau, each shown only when provided. 4. Per-card CTA with the activity in the query string.

## Tasks to do

### `1)` Box data

> Cards can show photo and details without inventing text.

1. Extend `Box` with optional `image`, `project`, `duration`, `level`.
2. Crochet: `image` = `box-crochet-materiel.webp`, `project` = `Une peluche abeille en crochet`, `level` = `Découverte` (both visible on the delivered images). Leave `duration` unset; Couture and Peinture get no image and no detail text.

### `2)` Nos box page

> Each card shows what you receive and lets you sign up for that activity.

1. Render the photo when `image` exists, else `BoxIllustration`.
2. Render the detail rows only for the fields that exist.
3. Add a `Préviens-moi` link per card to `/me-prevenir?activity=<Crochet|Couture|Peinture>` with a PostHog `cta_click` (`placement: 'boxes_card'`, `activity`).
4. Change visible `Nos boxes` to `Nos box` (title, hero, description).

### `3)` Me prévenir form

> The activity from the card is pre-checked and consent info is shown.

1. Read `activity` from the loader's search params; pre-check the matching chip only when it is one of `ACTIVITIES`.
2. Move `OFFER_PRICES` out: read `estimatedPrice` from `SUBSCRIPTION_OFFERS`.
3. Add under the submit button the sentence "Ton email sert uniquement à te prévenir de l'ouverture. Tu peux te désinscrire à tout moment." plus a link `Politique de confidentialité` to `/policies/privacy-policy` (wording to be validated against the CNIL model by the team).
4. Keep the submit button label `Être informé·e`: it submits the form, it is not an entry CTA, so the shared label does not apply.

## Test acceptance criteria

| Task | Acceptance criteria                                                                                   |
| ---- | ----------------------------------------------------------------------------------------------------- |
| 1    | Type-checks; no invented duration text exists in the repo                                              |
| 2    | `/collections/all` shows the Crochet photo, pictograms for the two others, a CTA per card, no "Nos boxes" visible text |
| 3    | `/me-prevenir?activity=Couture` pre-checks Couture only; privacy sentence and link appear; submit still posts a lead; `npm run typecheck`, `npm run lint`, `npm run build` pass |
