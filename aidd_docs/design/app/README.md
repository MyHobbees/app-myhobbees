# www-app mockup (reference design)

The validated mockup of the app and webapp, "App Apprentissage & Communauté", copied from its Claude Design canvas (https://claude.ai/code/artifact/2150a821-edaf-4637-8527-64cb91985de6) on 2026-12-13. It is the visual source of truth for every `code/www-app` screen.

## What is here

| Path | What it is | Use it for |
| --- | --- | --- |
| `screenshots/mobile/*.png` | Each mobile artboard rendered at 390 px (Profil at full height, 1180 px) | Comparing a screen at a glance |
| `screenshots/desktop/*.png` | Each desktop artboard rendered at 1440x1000 | Comparing the desktop layout (>= 1024 px) |
| `screens/*.dc.html` | The artboards' source (HTML with inline styles) | Exact values: spacing, sizes, radii, colours, copy |
| `screens/canvas.json` | Artboard list, titles and sizes | Which artboard is which screen |
| `tokens/tokens.json`, `tokens/tokens.css` | The MyHobbees design system tokens | Checking a value against `src/constants/theme.ts` |
| `tokens/components.css` | The design system's button, icon button, link and badge classes | Checking `components/ui` against the source |

The `.dc.html` files only render inside the Claude Design viewer (they load `support.js` and `ds/...`): read them as source, look at the PNG for the rendering.

## Screen map

| Artboard (screenshot name) | Route | Main files |
| --- | --- | --- |
| Main | `/` | `src/app/(tabs)/index.tsx`, `progression-card.tsx`, `resume-card.tsx`, `next-box-card.tsx`, `badges-card.tsx` |
| Catalogue | `/tutos` | `src/app/(tabs)/tutos.tsx`, `tutorial-card.tsx`, `catalogue-state.tsx` |
| Lecteur | `/tutorial/[id]` | `src/app/tutorial/[id].tsx` |
| Evaluation | rating sheet after the final step of a tutorial | `rating-modal.tsx`, `celebration-modal.tsx` |
| Telechargements | `/telechargements` | `src/app/telechargements.tsx`, `src/lib/offline-downloads.ts` |
| Communaute | `/communaute` | `src/app/(tabs)/communaute.tsx`, `topic-card.tsx` |
| Sujet | `/community/topic/[id]` | `src/app/community/topic/[id].tsx`, `comment-row.tsx` |
| NouveauSujet | `/community/new` | `src/app/community/new.tsx` |
| Profil | `/profil` (+ `/profile/edit`) | `src/app/(tabs)/profil.tsx`, `difficulty-selector.tsx`, `my-boxes-list.tsx`, `push-opt-in.tsx` |
| Notifications | `/notifications` | `src/app/notifications.tsx` |
| Web-Accueil | `/` at desktop width | as Main, through `ResponsiveColumns` |
| Web-Catalogue | `/tutos` at desktop width | as Catalogue, through `ResponsiveGrid` |
| Web-Lecteur | `/tutorial/[id]` at desktop width | as Lecteur, steps in `SideColumn` |
| Web-Evaluation | rating dialog at desktop width | `rating-modal.tsx` |
| Web-Ruche | `/communaute` at desktop width | feed beside `TopicDetail` |
| Web-NouveauSujet | `/community/new` at desktop width | `DialogFrame` |
| Web-Profil | `/profil` at desktop width | identity column + settings |
| Web-Notifications | `/notifications` at desktop width | `desktop-top-bar.tsx` |

## How to integrate a screen

1. Open the screenshot and the `.dc.html` of the artboard. Take values from the source, never by eye from the PNG.
2. Map every colour, radius and size to the existing token in `src/constants/theme.ts` (`Palette`, `Colors`, `Tones`, `Radius`, `Control`) and every text style to a `ThemedText` type. A value with no token is either a missing token (add it to `theme.ts`, named after the design system token) or a mockup mistake: ask, do not hard-code it in a screen.
3. Build with the shared components of `src/components/ui` (see `aidd_docs/memory/design.md`); the design system classes in `tokens/components.css` map to them: `mh-btn` -> `AppButton`, `mh-icon-btn` -> `IconButton`, `mh-badge` -> `Badge`, `mh-link` -> a text link in `red700`.
4. Check the result against the reference at both widths (below) before calling the work done.

## Checking a screen against the mockup

```bash
cd code/www-app
npm run web                       # in another terminal, with EXPO_PUBLIC_API_URL pointing at an API with content
MH_EMAIL=... MH_PASSWORD=... npm run screens -- Main Web-Accueil   # no name: every screen
```

The script logs in through the API, captures each route at 390x844 and 1440x1000 into `code/www-app/.screens/{mobile,desktop}/<Artboard>.png` (git-ignored) and prints the reference to compare with. Use an account with catalogue access and some content; on stg, the back-office "Outils dev" page seeds it. Evaluation screens are not reachable by URL: compare them by completing a tutorial by hand.

Compare layout, hierarchy, spacing, colours, type and copy. Accept differences in data (names, counts, dates, photos) and the gaps listed below; fix everything else.

## What the mockup does not decide

- **Content:** every name, number, date and photo is fictional ("Camille", the Aquarelle and Macramé boxes, `[ADRESSE DE LIVRAISON]`). The real content comes from the API.
- **Images:** photos and video thumbnails are flat colour blocks standing for real media.
- **Missing states:** loading, error and empty states, the auth screens (`(auth)/*`), offline mode with no downloads, and dark mode are not drawn. Build them from the same tokens and components, consistent with the drawn screens.
- **Rules that win over the mockup:**
  - The level-2 difficulty is labelled "Intermédiaire" everywhere.
  - No emoji, no gradient, no shadow: icons are Lucide outline, 2 px stroke.
  - Copy is in French and uses "tu". A space goes before `!`, `?` and `:`, and apostrophes are typographic (`'` -> `’`).

## Updating the mockup

Change the canvas in Claude Design first, then copy the changed `.dc.html` here and re-render their PNGs, in the same commit as the code that follows them. A screen and its reference must never disagree on `dev`.
