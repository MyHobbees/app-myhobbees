# Architecture

## Stack

- Go (`chi` router) for the API, compiled to two entry points sharing the same `app.New()` router: a local HTTP server and an AWS Lambda handler
- React 19 across all three frontends, state via `zustand` in each
- React Router 7 (SSR) for the storefront, Vite + React Router 7 for the back-office, Expo + Expo Router for the mobile app

## How it fits together

```mermaid
flowchart LR
    Shop[www-shop] -->|/v1/checkout/session| API
    App[www-app] -.mock data, not wired yet.-> API
    BackOffice[www-back-office] -->|/v1| API[Go API]
    API -->|Checkout, webhooks| Stripe[(Stripe)]
    API -->|labels| EasyPost[(EasyPost)]
    API --> DB[(Postgres)]
```

## Key decisions

- The Go API builds once per target: `cmd/server` runs it over plain HTTP for local dev, `cmd/api` wraps the same router for Lambda via `aws-lambda-go-api-proxy` (see `code/api/internal/app`).
- Auth issues a JWT against a real `admins` table (email, bcrypt hash, `is_super_admin`), with a super-admin role gating admin management — see [auth.md](auth.md).
- `www-shop` ships outside this repo's GitHub Actions pipeline, to Vercel (Node runtime via `@vercel/react-router`); the other two frontends and the API deploy through `.github/workflows/ci-cd.yml` — see [deployment.md](deployment.md).

## Gotchas

- `www-app` web offline (#71): tutorials (MP4 Blob + detail JSON) live in IndexedDB (`src/lib/offline-db.ts`, one record per tutorial, single atomic put), `public/sw.js` caches the app shell (registered in production builds only). Web only, native stays on #90. Local copies are wiped on logout and re-checked at launch (`revalidateOfflineTutorials`).
- `www-app` runs entirely on fixtures under `src/lib/mock/`; it does not yet call the Go API.
- The Terraform for the Lambda function, API Gateway, RDS instance, and the S3+CloudFront fronts is written but commented out in `infrastructure/terraform/`; provisioning them is a deliberate, separate step from running `terraform.py`.
