# Mobile

## Platform

- Cross-platform via Expo + React Native, file-based routing with Expo Router (`src/app`)

## Navigation

```mermaid
flowchart LR
    Root[Root Stack] --> Tabs["(tabs): Accueil, Tutos, La ruche, Profil"]
    Root --> Tutorial["tutorial/[id]"]
    Root --> Box["box/[id]"]
    Root --> Topic["community/topic/[id]"]
    Root --> NewTopic["community/new (modal)"]
    Root --> Notifications["notifications (modal)"]
    Root --> ProfileEdit["profile/edit (modal)"]
```

- Tabs use `expo-router/unstable-native-tabs` (`src/components/app-tabs.tsx`, with a `.web.tsx` fallback for the web target)

## Desktop web layout (#88)

- Breakpoint 1024 px, content max 1200 px, constants and pure helpers in `src/lib/layout.ts` (tested in `src/lib/__tests__/layout.test.ts`); `useIsDesktop()` (`src/hooks/use-is-desktop.ts`) is true only on web at or above the breakpoint, so native and narrow windows keep the mobile layout and switch live on resize
- `app-tabs.web.tsx` renders a full-width top bar on desktop (wordmark, Accueil, Tutos, La ruche, bell with unread badge, profile) and the bottom bar below the breakpoint; the bar itself lives in `components/desktop-top-bar.tsx` (`DesktopTopBarFrame`, `DesktopNavLink`, `DesktopProfileLink`) and `DesktopNav` (router-driven) reuses it on screens outside the tabs: `Screen topNav` (tutorial, box, downloads) and notifications
- Two columns through `ResponsiveColumns` + `SideColumn` (`src/components/responsive-columns.tsx`): children keep their mobile order, only wrapping a block in `SideColumn` sends it to the side column on desktop; used by Home, tutorial player (steps on the side), Profile (identity on the left)
- `ResponsiveGrid` (3 columns) for the tutorial catalogue; Ruche shows the feed beside `TopicDetail` (exported from `community/topic/[id].tsx`, `TopicCard` takes `onSelect`)
- `DialogFrame` turns `community/new` into a centred dialog (`transparentModal` in `_layout.tsx`); `RatingModal` fades instead of sliding. `notifications` and `profile/edit` stay full-screen modals
- Focus ring: global `:focus-visible` rule in `src/global.css`

## Native access

- `expo-image-picker` for the avatar/post photos (photos permission declared in `app.json`); `profile/edit` validates the picked asset client-side (`src/lib/avatar.ts`: jpeg/png/webp, 5 MB) before the pre-signed upload, shows initials on a palette colour without an avatar
- `expo-video` for tutorial media

## State and storage

- `zustand` stores (`src/stores/use-profile-store.ts`, `use-progression-store.ts`) hold profile and progression (XP, badges, downloads, ratings) in memory only, with no `persist` middleware — state resets on app restart
- The community tab, topic and new-topic screens call `/v1/app/forum` through `src/lib/forum-api.ts` and `src/stores/use-forum-store.ts` (cursor-paginated feeds, optimistic likes with rollback, photo uploads through pre-signed PUT with progress)
- Shipments (#79): `src/lib/shipments.ts` + `src/stores/use-shipments-store.ts` call `GET /v1/app/me/shipments`; home shows `NextBoxCard` (hidden without `nextShipment`, links to the profile difficulty selector), the profile lists `MyBoxesList` with a "Suivre" button opening `trackingUrl` through `Linking.openURL` once shipped
- Web Push (#86, web only, never native): `public/sw.js` handles `push` (shows the notification, `tag` dedups merged ones) and `notificationclick` (focuses or opens the notification `link`, relative paths resolve on the app origin, falls back to `/notifications`); `src/lib/web-push.ts` holds the pure state resolution (`resolvePushState`, `canOfferPush`, `urlBase64ToUint8Array`, tested) and the browser calls (`getPushState`, `enablePush` requests the permission first to keep the user gesture, then reads `GET /v1/app/push-config`, subscribes with the VAPID public key and posts the subscription; `disablePush`). `src/components/push-opt-in.tsx`: `PushPreference` (switch under the profile notification toggles) and `PushOptInBanner` (home, only after the first earned XP, dismissal kept in `localStorage`). iOS Safari tabs show an "add to home screen" explanation because push only exists for installed web apps. The service worker only registers in production builds, so push is unavailable under `expo start --web`. Logout (`use-auth-store.ts`) deletes the subscription on the server and in the browser (`detachPush`, explicit token), and every `getPushState` re-posts the live subscription (idempotent upsert), so a server row lost to the 10-per-user cap or an endpoint takeover heals; a subscription made with another VAPID public key is dropped (state `idle`) and recreated on the next opt-in; an expired app token logs the user out and therefore also unsubscribes the browser, so the opt-in must be redone after logging back in. The service worker is awaited up to 4 s (`serviceWorker.ready`) because an installed iOS app registers it only on `load`. The server config is read first, so nothing (not even the iOS install hint) shows while the keys are unset
- The notifications screen (modal), the bell badge and the profile toggles call `/v1/app/notifications` and `/v1/app/me/notification-preferences` through `src/lib/notifications-api.ts` and `src/stores/use-notifications-store.ts` (cursor pagination, optimistic read and preference changes with rollback, cleared on logout); the notifications mock is gone
- Difficulty selector (#157): `DifficultySelector` reads `nextShipment` (`box.level` = selected, `canChange`, `changeDeadline`) from the shipments store and saves through `changeNextBoxLevel(level)` (`PUT /v1/app/me/subscription/next-box` `{level}`, then re-fetch shipments; returns an error message or null, previous choice kept on failure). Levels 1..3 map to `decouverte`/`niveau1`/`approfondissement`; mapping, selector state (`unavailable`/`locked`/`open`) and 404/409 messages live in `src/lib/difficulty.ts`. No confirmation dialog: `Alert.alert` is a no-op on the web export. `difficulty`, `subscriptionTheme`, `nextShipmentDate` and `lib/mock/gamification.ts` are gone
- Everything else still comes from static fixtures in `src/lib/mock/`

## Build and release

- No EAS config (no `eas.json`): the app is exported as a static web bundle (`app.json`'s `web.output: "static"`) and pushed to S3 + CloudFront by `infrastructure/scripts/deploy.react-native.py`, the same path as the back-office — not a native App Store/Play Store build
