# Mobile

## Platform

- Cross-platform via Expo + React Native, file-based routing with Expo Router (`src/app`)

## Navigation

```mermaid
flowchart LR
    Root[Root Stack] --> Tabs["(tabs): Accueil, Tutos, Communauté, Profil"]
    Root --> Tutorial["tutorial/[id]"]
    Root --> Box["box/[id]"]
    Root --> Topic["community/topic/[id]"]
    Root --> NewTopic["community/new (modal)"]
    Root --> Notifications["notifications (modal)"]
    Root --> ProfileEdit["profile/edit (modal)"]
```

- Tabs use `expo-router/unstable-native-tabs` (`src/components/app-tabs.tsx`, with a `.web.tsx` fallback for the web target)

## Native access

- `expo-image-picker` for the avatar/post photos (photos permission declared in `app.json`); `profile/edit` validates the picked asset client-side (`src/lib/avatar.ts`: jpeg/png/webp, 5 MB) before the pre-signed upload, shows initials on a palette colour without an avatar
- `expo-video` for tutorial media

## State and storage

- `zustand` stores (`src/stores/use-profile-store.ts`, `use-progression-store.ts`) hold profile and progression (XP, badges, downloads, ratings) in memory only, with no `persist` middleware — state resets on app restart
- The community tab, topic and new-topic screens call `/v1/app/forum` through `src/lib/forum-api.ts` and `src/stores/use-forum-store.ts` (cursor-paginated feeds, optimistic likes with rollback, photo uploads through pre-signed PUT with progress)
- The notifications screen (modal), the bell badge and the profile toggles call `/v1/app/notifications` and `/v1/app/me/notification-preferences` through `src/lib/notifications-api.ts` and `src/stores/use-notifications-store.ts` (cursor pagination, optimistic read and preference changes with rollback, cleared on logout); the notifications mock is gone
- Everything else still comes from static fixtures in `src/lib/mock/`

## Build and release

- No EAS config (no `eas.json`): the app is exported as a static web bundle (`app.json`'s `web.output: "static"`) and pushed to S3 + CloudFront by `infrastructure/scripts/deploy.react-native.py`, the same path as the back-office — not a native App Store/Play Store build
