---
status: done
---

<!-- Fill or omit these sections; never add, rename, or reorder one. -->

# Instruction: Offer pages

## Architecture projection

> Tree of the final files. ✅ create · ✏️ modify · ❌ delete

```txt
code/www-shop/app/
├── components/
│   ├── HowItWorks.tsx               ✅ 3-step block extracted from the home DreamSection
│   ├── SubscriptionOfferPage.tsx    ✏️ new structure, single CTA label, price, vignettes, examples
│   └── ...
├── lib/
│   ├── ctaLabel.ts                  ✅ `NOTIFY_CTA_LABEL`, `FREE_SIGNUP_NOTE`
│   └── subscriptionOffers.ts        ✏️ tagline, estimatedPrice, media, included with icons, examples
├── routes/
│   └── _index.tsx                   ✏️ DreamSection uses HowItWorks, heading "Comment ça marche"
└── styles/app.css                   ✏️ styles for vignettes, examples, price note, media caption
```

## User Journey

```mermaid
flowchart TD
  A[Visitor opens /abonnements/box-creative] --> B[Sees open box photo, hook, 30 € / mois tarif prévisionnel]
  B --> C[Reads How it works, What is included, Examples]
  C --> D[Clicks Préviens-moi à l'ouverture]
  D --> E[/me-prevenir?offer=box-creative]
```

## Test Scope

```mermaid
---
title: Test scope
---
journey
  section Setup
    Start the dev server => offer pages reachable: 5: cli
  section Happy path
    Open /abonnements/box-creative => hero shows box-crochet-peluche with caption Exemple : box Crochet and mention visuel non contractuel: 5: browser
    Read under the title => hook sentence "Chaque mois, une nouvelle activité créative livrée chez toi..." is shown: 5: browser
    Scroll => "Comment ça marche" 3 steps come right after the hero, before "Ce qui est inclus": 5: browser
    Read price => "30 € / mois, tarif prévisionnel" replaces "Tarif bientôt disponible": 5: browser
    Click the hero CTA => lands on /me-prevenir?offer=box-creative, button label was "Préviens-moi à l'ouverture", note "Inscription gratuite, aucun paiement aujourd'hui." sits under it: 5: browser
  section Edge case - other formulas
    Open /abonnements/box-app and /abonnements/app-only => same structure, prices 35 € and 10 € tarif prévisionnel, no "Être informé du lancement" left: 1: browser
  section Edge case - narrow screen
    Open the page at 375 px => no horizontal scroll, vignettes stack: 1: browser
```

## Wireframe

```txt
┌──────────────────────────────────────────────┐
│ [badge] Box créative surprise                │ 1
│ hook sentence                    ┌─────────┐ │
│ 30 € / mois, tarif prévisionnel  │ photo   │ │ 2
│ [Préviens-moi à l'ouverture]     │ caption │ │
│ Inscription gratuite, aucun…     └─────────┘ │
├──────────────────────────────────────────────┤
│ Comment ça marche  ① ─ ② ─ ③                 │ 3
├──────────────────────────────────────────────┤
│ Ce qui est inclus  [matériel][outils]        │ 4
│                    [guide][surprise]  photo  │
├──────────────────────────────────────────────┤
│ Exemples  [crochet][couture][peinture]       │ 5
├──────────────────────────────────────────────┤
│ Prochaine étape  [Préviens-moi à l'ouverture]│ 6
└──────────────────────────────────────────────┘
```

1. Title, badge, hook, price, CTA, free-signup note. 2. Hero image with caption. 3. Shared 3-step block. 4. Icon vignettes (matériel, outils, guide, surprise) plus open-box photo. 5. Three example cards. 6. Repeated CTA.

## Tasks to do

### `1)` Shared CTA copy and price data

> One label and one price source for every offer.

1. Create `lib/ctaLabel.ts` exporting the label `Préviens-moi à l'ouverture` and the note `Inscription gratuite, aucun paiement aujourd'hui.`.
2. In `subscriptionOffers.ts` add `estimatedPrice` (`30 €`, `35 €`, `10 €`, label `/ mois, tarif prévisionnel`) to each offer; drop `finalCtaLabel` and use the constant.
3. Replace `tagline` of `box-creative` and `box-app` by the requested hook sentence for `box-creative`; keep each other formula's own tagline.
4. `media`: `box-creative` and `box-app` use `box-crochet-peluche.webp` with `caption: 'Exemple : box Crochet'` and the `visuel non contractuel` mention; `app-only` keeps `box-my-hobbees.webp`.

### `2)` Extract How it works

> The home steps are reusable.

1. Move `DREAM_STEPS` and the steps list markup out of `_index.tsx` into `components/HowItWorks.tsx` (heading prop, no CTA).
2. Home keeps its section wrapper and CTA; rename its heading from `Le tout en un rêve !` to `Comment ça marche`.

### `3)` Offer page structure

> The page answers "what do I get and why sign up" before the footer.

1. Render the price from `estimatedPrice` (keep the `purchase` and real `price` branches untouched).
2. Show the media caption and `visuel non contractuel` under the hero image.
3. Insert `HowItWorks` directly under the hero block.
4. Replace the `included` text list by icon vignettes (matériel, outils, guide, surprise, plus the extra items for the app formulas) with lucide icons; for `box-creative` add `box-crochet-materiel.webp` beside them.
5. Add an `Exemples` section with 3 cards (crochet with photo and finished plush, couture and peinture with pictogram via `BoxIllustration` and the content list from `lib/boxes.ts`); shown on `box-creative` and `box-app` only.
6. Use the CTA constant for both `OfferCta` placements and show the free-signup note under each; remove the old `reassurance` note and "Les vrais abonnements Shopify arrivent bientôt" wording.

## Test acceptance criteria

| Task | Acceptance criteria                                                                                       |
| ---- | --------------------------------------------------------------------------------------------------------- |
| 1    | No source string "Être informé du lancement" or "Tarif bientôt disponible" remains in `www-shop/app`        |
| 2    | Home and offer pages render the same 3 steps from one component; home heading reads "Comment ça marche"    |
| 3    | `/abonnements/box-creative` shows hook, caption, steps, vignettes, 3 examples, price and the single CTA label twice; layout holds at 375 px; `npm run typecheck`, `npm run lint`, `npm run build` pass |
