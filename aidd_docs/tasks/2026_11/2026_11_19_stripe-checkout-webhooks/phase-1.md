---
status: done
---

# Instruction: Stripe client and webhook signature verification

## Architecture projection

> Tree of the final files. ✅ create · ✏️ modify · ❌ delete

```txt
code/api/
├── internal/
│   └── stripe/
│       ├── client.go        ✅ minimal HTTP client: FromEnv, CreateCheckoutSession, GetSubscription
│       ├── client_test.go   ✅ ErrNotConfigured + httptest.Server-mocked request/response assertions
│       ├── webhook.go       ✅ VerifyWebhookSignature, ParseEventEnvelope
│       └── webhook_test.go  ✅ valid/invalid/expired signature cases
├── .env.example              ✏️ add STRIPE_SECRET_KEY, STRIPE_WEBHOOK_SECRET
└── .env                      ✏️ add the same two keys (local dev sandbox test key)
```

## User Journey

```mermaid
flowchart TD
  A[Route handler calls stripe.FromEnv] --> B{STRIPE_SECRET_KEY set?}
  B -- no --> C[ErrNotConfigured]
  B -- yes --> D[Client ready]
  D --> E[CreateCheckoutSession / GetSubscription: form-encoded POST/GET to api.stripe.com]
  F[Webhook handler has raw body + Stripe-Signature header] --> G[VerifyWebhookSignature]
  G -- invalid or expired --> H[error]
  G -- valid --> I[ParseEventEnvelope: id, type, raw data.object]
```

## Test Scope

```mermaid
---
title: Test scope
---
journey
  section Happy path
    Build signed test payload with known secret => VerifyWebhookSignature returns nil: 5: cli
    Call stripe.FromEnv with STRIPE_SECRET_KEY unset => returns ErrNotConfigured, no panic: 5: cli
    POST to CreateCheckoutSession against an httptest.Server stub => correct path, Bearer header and form body sent, id/url parsed back: 5: cli
  section Edge case - tampered payload
    Flip one byte of the payload after signing => VerifyWebhookSignature returns an error: 5: cli
  section Edge case - expired timestamp
    Sign with a timestamp 400s in the past (tolerance is 300s) => VerifyWebhookSignature returns an error: 5: cli
  section Edge case - malformed header
    Header missing the t= field => VerifyWebhookSignature returns an error, never panics: 5: cli
```

## Tasks to do

### `1)` Minimal Stripe HTTP client

> Same shape as `internal/shopify/client.go`: env-configured, `ErrNotConfigured`, 20s timeout, no silent retry.

1. `code/api/internal/stripe/client.go`, package `stripe`:
   - `var ErrNotConfigured = errors.New("stripe not configured")`
   - `type Client struct { secretKey string; baseURL string; http *http.Client }` — `baseURL` defaults to `https://api.stripe.com` in `FromEnv`, left unexported so `client_test.go` (same package) can point it at an `httptest.Server` the way `internal/posthog/client_test.go` does with its `host` field; this repo has no precedent for hitting a real third-party API from `go test`, and posthog's mocked-server pattern is the one to follow here, not a live-skip test
   - `func FromEnv() (*Client, error)`: reads `STRIPE_SECRET_KEY`; empty → `ErrNotConfigured`; else `&Client{secretKey: key, baseURL: "https://api.stripe.com", http: &http.Client{Timeout: 20 * time.Second}}`
   - `func (c *Client) do(ctx context.Context, method, path string, form url.Values, out any) error`: builds `c.baseURL + "/v1" + path`, `Authorization: Bearer <secretKey>`, `Content-Type: application/x-www-form-urlencoded` for POST with the encoded form body; non-2xx response body is surfaced verbatim in the returned error (mirror `shopify.Client.Query`'s `fmt.Errorf("stripe responded with status %d", ...)` style, include the response body since Stripe's error JSON names the bad param)
   - `type CheckoutSession struct { ID string; URL string }` — only the 2 fields the checkout route needs from the create response; unmarshal from `{"id": "...", "url": "..."}`
   - `func (c *Client) CreateCheckoutSession(ctx context.Context, form url.Values) (*CheckoutSession, error)`: `POST /v1/checkout/sessions`; the caller (phase 2) builds `form` since the param shape differs by mode — this function stays mode-agnostic
   - `type SubscriptionItem struct { CurrentPeriodEnd int64 \`json:"current_period_end"\` }`
   - `type Subscription struct { ID string \`json:"id"\`; Customer string \`json:"customer"\`; Status string \`json:"status"\`; Items struct{ Data []SubscriptionItem \`json:"data"\` } \`json:"items"\` }`, matching `items.data[0].current_period_end` (verified: no flat `current_period_end` on Subscription anymore)
   - `func (c *Client) GetSubscription(ctx context.Context, id string) (*Subscription, error)`: `GET /v1/subscriptions/{id}`
   - This same `Subscription` type is reused in phase 3 to unmarshal `customer.subscription.updated`/`.deleted` webhook payloads directly — Stripe sends the full Subscription object as `data.object` for those events, same shape as this API response, so one struct covers both call sites

### `2)` Webhook signature verification

> Hand-rolled from the verified `stripe-go` algorithm — no SDK.

1. `code/api/internal/stripe/webhook.go`, package `stripe`:
   - `const webhookTolerance = 300 * time.Second`
   - `var ErrInvalidSignature = errors.New("invalid stripe webhook signature")`
   - `func VerifyWebhookSignature(payload []byte, sigHeader, secret string) error`:
     - split `sigHeader` on `,`, each part on first `=`; collect `t` (parse int64) and every `v1` (hex-decode); unknown keys ignored (per Stripe's own forward-compat note)
     - missing `t` or zero `v1` signatures → `ErrInvalidSignature`
     - `time.Since(time.Unix(t, 0)) > webhookTolerance` → `ErrInvalidSignature` (do not special-case this into a different error; the route only needs "reject with 400", not why)
     - `mac := hmac.New(sha256.New, []byte(secret)); fmt.Fprintf(mac, "%d.", t); mac.Write(payload)`; compare `mac.Sum(nil)` against each decoded `v1` with `hmac.Equal`; any match → `nil`
     - no match → `ErrInvalidSignature`
   - `type EventEnvelope struct { ID string; Type string; Data struct{ Object json.RawMessage } }`
   - `func ParseEventEnvelope(payload []byte) (*EventEnvelope, error)`: `json.Unmarshal` into `EventEnvelope`; the webhook route (phase 3) unmarshals `Data.Object` again into the specific type it needs per event `Type`

### `3)` Local env wiring

1. `code/api/.env.example`: add a `STRIPE_SECRET_KEY=` / `STRIPE_WEBHOOK_SECRET=` block near the existing `SHOPIFY_*` block, same blank-value style.
2. `code/api/.env`: add the same two keys, filled with the authenticated sandbox's test secret key (`stripe config --list` / Dashboard → Developers → API keys, test mode) and a placeholder webhook secret (`stripe listen` prints the real one when phase 4 tests the webhook locally).

## Test acceptance criteria

| Task | Acceptance criteria |
| ---- | -------------------- |
| 1 | `stripe.FromEnv()` with `STRIPE_SECRET_KEY` unset returns `ErrNotConfigured`; with an `httptest.Server` stub standing in for `api.stripe.com`, `CreateCheckoutSession` sends the exact method/path/Bearer header/form body and correctly parses `{id, url}` back |
| 2 | A payload signed with `VerifyWebhookSignature`'s own algorithm at the current time verifies as `nil`; the same payload with one byte flipped, or signed 400s in the past, or with a header missing `t=`, each return a non-nil error without panicking |
| 3 | `go vet ./...` passes; a developer can start the local server with `STRIPE_SECRET_KEY` set and see no "not configured" log line |
