# Deployment

## Pipeline

- GitHub Actions (`.github/workflows/ci-cd.yml`), push-triggered only (the matching `pull_request` triggers exist but every job is gated `if: ... && github.event_name == 'push'`, so PR runs do nothing)
- Push to `dev` runs the `stg` jobs, push to `main` runs the `prd` jobs; no other branch deploys
- `www-shop` is not in this pipeline — it deploys to Vercel (its own Git integration or `vercel deploy`);  see [architecture.md](architecture.md)

```mermaid
flowchart LR
    push[push to dev/main] --> tf[terraform: fronts, database, api]
    tf --> deploy[deploy: assets, back-office, app]
    tf --> migrate[migrate database - prd only]
    migrate --> deployapi[deploy: api]
    tf --> deployapi
```

- `deploy-api-prd` also needs `migrate-database-prd` (not just `terraform-api-prd`): the API now reads the `admins` table on every login (`bootstrapFirstSuperAdmin`), so it must never go live ahead of the migration that creates it — see [auth.md](auth.md)
- stg has no `migrate-database-stg` job in this push pipeline at all (removed): the stg instance is normally stopped (it auto-stops after idling — see [infra.md](infra.md)), so a push-triggered migration attempt routinely timed out against a database that wasn't running. `deploy-api-stg` only ever needs `terraform-api-stg`. Migrations for stg are now triggered on demand instead, straight from the back-office's "Démarrer le staging" action, once the instance reports `available` — see [infra.md](infra.md)'s "Staging DB control exception" section for the full mechanism.

- All AWS-side work (Terraform apply, S3/Lambda deploy, migrations) runs through Python scripts in `infrastructure/scripts/` using `boto3`, not Terraform Cloud or a PaaS
- Optional GitHub secrets `TF_STG__MAIL_ENABLED`/`MAIL_FROM`/`MAIL_REPLY_TO` and `TF_PRD__*` are mapped in the `terraform-api-*` jobs of `.github/workflows/ci-cd.yml` and listed in `terraform.py` `OPTIONAL_SECRETS` (empty = skipped, mail stays disabled); see [infra.md](infra.md) for the SES prerequisites

## Environments

- `loc`, `stg`, `prd`, each with its own Terraform/deploy variables under `environments/<env>/`
- `www-back-office` detects which one it's talking to by calling the public `GET /health` (which echoes `APP_ENV` as `env`) once at app load (`initEnv()` in `src/stores/env.ts`, called from `main.tsx`), never persisted and never a build-time Vite var — a stale/cached value could drift from the server actually being hit. A failed/unreachable call leaves `env` at `null`, treated as "not stg" by every gate (fail-closed). This is the same mechanism `src/components/layout/app-layout.tsx`'s `superAdminOnly` nav filter uses, extended with a `stgOnly` flag: currently only "Outils dev" (`/dev-tools`) carries it, since that page now seeds/cleans the `leads` table directly in Postgres (Postgres only) and only makes sense on the one shared environment nobody can just `psql` into — see [api.md](api.md). The server-side guard is the actual source of truth (`APP_ENV == "stg"` exactly, in `code/api/internal/routes/leads.go`'s `SeedLeads`/`CleanupSeedLeads`); the nav filter only hides the entry point, it is not the security boundary.

## Monitoring

- CloudWatch log groups and alarms are scaffolded per service (`infrastructure/terraform/*/cloudwatch.tf`) but commented out alongside the rest of the infra resources; alarms are designed console-only with no SNS/email action — see [infra.md](infra.md)
