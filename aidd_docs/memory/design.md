# Design

## System

- `www-back-office`: shadcn (Radix primitives + `class-variance-authority`) on Tailwind v4, generated components under `src/components/ui/`
- `www-shop`: hand-written components under `app/components`, plain CSS custom properties, no component library or utility-class framework

Each frontend defines its own tokens independently; there is no shared design-token package, but both (and `www-app`) use the same brand palette (pink `#EF476F`/`#ef476f`, gold `#F9C74F`, green `#4E6E58`).

## Tokens

- `www-back-office`: `src/index.css`, Tailwind `@theme inline` mapped to CSS vars under `:root` / `.dark`, toggled by `src/stores/theme.ts`
- `www-shop`: `app/styles/app.css`, plain `:root` CSS custom properties (`--color-*`, `--radius-*`, `--font-*`)

## www-app design system (mockup "App Apprentissage & Communauté")

- The mockup lives in the repo at `aidd_docs/design/app/`: rendered screenshots (390 px mobile, 1440 px desktop), the artboards' HTML source for exact values, the design system tokens, and the artboard -> route -> files map. Read its `README.md` before building or changing any `www-app` screen. Then check the screen against its reference with `npm run screens` (`code/www-app/scripts/capture-screens.mjs`) at both widths before calling the work done
- Rules that win over the mockup: the level-2 difficulty is "Intermédiaire"; no emoji, gradient or shadow; Lucide outline icons; French with "tu" and a space before `!`, `?` and `:`. Mockup data is fictional, and loading, error, empty, auth and dark states are not drawn

- Tokens in `src/constants/theme.ts`: `Palette` (raw brand colours), `Colors` (semantic light/dark keys, same names as before plus `primaryHover`, `outline`, `border`, `surface{Yellow,Blue,Pink}`, `onSurfaceBlue`, `successSoft`, `track`, `fill`), `Tones` (pink/blue/yellow/green fill + badge colours, every box theme in `lib/theme-style.ts` has a `tone`), `Radius` (`sm` 4, `card` 16, `lg` 20, `xl` 24, `full`), `Control` (height 40, min width 100, badge 20, icon 20, search 44, chip 36, disabled opacity .5), fonts Fredoka 600 (titles) and Hind 400/500/600/700 (body)
- `ThemedText` types follow the mockup scale: `display`, `title` (h1 48), `h2`, `subtitle` (h3 32), `h4`, `h5`, `default` (body), `small` (body-sm), `caption`, `captionBold`, `badge`
- Shared UI in `src/components/ui`: `AppButton` (pill, `primary|secondary|outline|ghost`, optional lucide `icon`), `IconButton` (40x40 radius 4, tones, unread `count`), `Badge`, `Card` (tones white/yellow/blue/pink/cream), `Chip` (filter), `SearchField`, `AppInput`, `ProgressBar` (green fill by default); `Screen` takes `background` (`cream|pink|blue`), `header` (cream band on mobile, inline on desktop) and `topNav` (desktop top bar for screens outside the tabs); `NotificationsBell` is the blue bell used by `ScreenHeader` and the desktop top bar
- One component set: the former always-light `components/community/*` copies and `constants/community-style.ts` are gone; forum, profile and notification screens use `ThemedText` (+ `defaultBold`, `h6`, optional `color`), `AppButton` (`size` md/lg/xl), `IconButton` (`round`, tone `sky`), `Chip`, `Badge`, `Avatar` (initials on an accent tone), `AppInput`/`FormField`, `ToggleSwitch`, `TopBar`, `DialogShell` from `components/ui`, with surfaces from `useTheme()` so dark mode stays derived and readable. `tagToneFor` follows the box theme tone
- Web navigation: `app-tabs.web.tsx` renders the 84 px bottom bar on mobile and the cream top bar on desktop; native keeps `NativeTabs` tinted with the same tokens

## Components

- `www-back-office`: shadcn primitives (`button`, `card`, `input`, `table`, `sidebar`, ...) composed into domain components under `components/orders`, `components/layout`
- `www-shop`: feature components directly under `app/components` (`Header`, `Footer`, `AddToCartButton`, `SubscriptionOfferPage`, ...), no generated primitive layer

## Accessibility

- `www-shop` lints with `eslint-plugin-jsx-a11y`; `www-back-office` relies on `oxlint`'s defaults only. No explicit contrast/ARIA bar is documented beyond that.
