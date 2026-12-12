# Ecosystem

```mermaid
flowchart LR
  Human([Human])
  Agent([Agent])
  App([App])
  Vcs["GitHub · vcs.md"]
  Tracker["GitHub Issues · backlog.md"]
  Stripe["Stripe · integration.md"]
  EasyPost["EasyPost · integration.md"]
  Aws["AWS · infra.md"]

  Agent -- cli --> Vcs
  Agent -- cli --> Tracker
  Agent -- cli --> Aws
  Human -- web --> Stripe
  Human -- web --> EasyPost
  App -- http --> Stripe

  Vcs -- "push to main/dev" --> Aws
```
