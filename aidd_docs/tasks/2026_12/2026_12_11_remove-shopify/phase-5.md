---
status: done
---

<!-- Fill or omit these sections; never add, rename, or reorder one. -->

# Instruction: Docs and memory cleanup

## Architecture projection

> Tree of the final files. ✅ create · ✏️ modify · ❌ delete

```txt
aidd_docs/memory/
├── api.md, architecture.md, auth.md, codebase-map.md, deployment.md, ecosystem.md   ✏️
├── forms.md, infra.md, navigation.md, project-brief.md, seo.md, testing.md          ✏️
└── integration.md                          ✏️ Stripe and EasyPost replace the Shopify sections
```

## User Journey

```mermaid
flowchart TD
  A[Read memory files] --> B[Describe Stripe, EasyPost, Postgres only]
```

## Test Scope

```mermaid
---
title: Test scope
---
journey
  section Setup
    Phases 1 to 4 merged => code state final: 5: system
  section Happy path
    Search the docs for Shopify => no match outside historical task folders: 5: cli
```

## Tasks to do

### `1)` Rewrite memory

> Docs describe the system as it is.

1. Rewrite each mention, in particular `integration.md` (Stripe, EasyPost), `architecture.md` diagram, `infra.md` deployment line.
2. Leave `aidd_docs/tasks/*` history untouched.

## Test acceptance criteria

| Task | Acceptance criteria                                                                  |
| ---- | ------------------------------------------------------------------------------------ |
| 1    | `grep -ril shopify aidd_docs --exclude-dir=tasks` is empty                            |
