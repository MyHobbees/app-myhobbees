---
status: done
---

<!-- Fill or omit these sections; never add, rename, or reorder one. -->

# Instruction: Delete Shopify from API, infra and CI

## Architecture projection

> Tree of the final files. ✅ create · ✏️ modify · ❌ delete

```txt
code/api/
├── internal/shopify/                       ❌ whole package
├── internal/routes/shopify.go              ❌
├── internal/app/app.go, app_test.go        ✏️ unmount /shopify
├── internal/auth/auth_test.go              ✏️ use another protected route
├── internal/routes/admins.go               ✏️ comment wording
└── .env.example                            ✏️ drop SHOPIFY_*
infrastructure/
├── terraform/api/lambda.tf                 ✏️ drop SHOPIFY_* env and variables
├── scripts/terraform.py                    ✏️ drop shopify_* secrets
environments/{stg,prd}/
├── variables.{stg,prd}.tf                  ✏️
└── .env.{stg,prd}.terraform.example        ✏️
.github/workflows/ci-cd.yml                 ✏️ drop TF_*__SHOPIFY_* env lines
```

## User Journey

```mermaid
flowchart TD
  A[Merge to dev] --> B[stg Terraform plan has no shopify vars]
  B --> C[Release dev to main]
  C --> D[prd Terraform applies, Lambda redeployed]
  D --> E[Delete TF_*__SHOPIFY_* GitHub secrets]
```

## Test Scope

```mermaid
---
title: Test scope
---
journey
  section Setup
    Phases 1 to 3 merged, nothing calls /v1/shopify => safe to delete: 5: system
  section Happy path
    go build and go test => pass without the shopify package: 5: cli
    terraform plan stg => only the Lambda env change, no destroy: 5: cli
  section Edge case - removed route
    GET /v1/shopify/status => 404: 1: api
```

## Tasks to do

### `1)` API code

> No Shopify package, route or test reference.

1. Delete the package and route, unmount it, fix tests that used `/v1/shopify/status`.

### `2)` Infra and CI

> No Shopify variable or secret declared anywhere.

1. Remove variables, env wiring, secret lists and workflow env lines for stg and prd.
2. After the prd release, delete the GitHub secrets `TF_STG__SHOPIFY_*` and `TF_PRD__SHOPIFY_*` (manual).

## Test acceptance criteria

| Task | Acceptance criteria                                                                                   |
| ---- | ----------------------------------------------------------------------------------------------------- |
| 1    | `go build ./...` and `go test ./...` pass; `/v1/shopify/*` answers 404                                  |
| 2    | `grep -ri shopify infrastructure environments .github code/api` is empty; terraform plan shows no resource destroyed |
