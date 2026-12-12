# Plan: Boxtal shipping labels (issue #149)

Replace `internal/easypost` by `internal/boxtal`; keep `POST /v1/orders/{id}/label` contract (`ok`, `labelUrl`, `trackingCode`, `trackingUrl`, French errors).

## Sources and confidence

Official docs (https://developer.boxtal.com/fr/en/apiv3/guide and subpages) are an Angular SPA: not readable by WebFetch/curl (empty shell, content loaded client-side). Wire format below comes from open-source community clients, NOT official docs, and is unverified against the sandbox:

- https://github.com/ErnadoO/boxtal (PHP, README + `src/BoxtalClient.php`, `src/Shipping/*`, `src/Webhook/*`)
- https://github.com/cguillerminet/boxtal-sdk (TypeScript, `src/config.ts`, `src/types.ts`, `src/resources/shippingOrders.ts`)
- Search result summary of https://developer.boxtal.com/fr/en/apiv3/guide/order-api-v3 (order endpoint, offer code or id, `shippingOrder.id`, documents/tracking through events)

## Wire format used

- Base URL: prod `https://api.boxtal.com`, sandbox `https://api.boxtal.build`; prefix `/shipping/v3.1`.
- Auth: HTTP Basic `accessKey:secretKey` (community clients also support a Bearer token exchange, not used).
- Envelope: success `{"content": ...}`; errors `{"errors":[{"code","field","message"}]}`-like (parse defensively).
- `POST /shipping/v3.1/shipping-order` body: `{shippingOfferCode, labelType:"PDF_A4", insured:false, shipment:{fromAddress, toAddress, packages:[{type:"PARCEL", weight(kg), length,width,height(cm), value:{value,currency:"EUR"}, content:{id,description}}], externalId}}`; address = `{type:"RESIDENTIAL"|"BUSINESS", contact:{firstName,lastName,email,phone,company?}, location:{street,number?,postalCode,city,countryIsoCode}}`. Response `content.id` (order id) and `status` PENDING/REQUESTED/CONFIRMED/CANCELLED.
- Label is asynchronous: `GET .../shipping-order/{id}/shipping-document` -> `content:[{type:"LABEL",format,url}]`; while not ready the API answers HTTP 422 with code `NoShippingDocumentException` or `UnexpectedException` (treat both as "not yet").
- Tracking: `GET .../shipping-order/{id}/tracking` -> `content:[{trackingNumber, packageTrackingUrl, status...}]`; not-ready codes `NoPackageTrackingFoundException`/`UnexpectedException`.
- Cancel: `DELETE .../shipping-order/{id}`.
- No v3 quote endpoint: offer comes from configuration, default `POFR-ColissimoAccess` (unverified, from community README).
- Webhook (not wired here): `x-bxt-signature` = HMAC-SHA256 of raw body with the secret chosen at subscription; events `DOCUMENT_CREATED`, `TRACKING_CHANGED`.

## Design

- `internal/boxtal/client.go`: `Client`, `FromEnv()` (`ErrNotConfigured` when key/secret missing), `New(accessKey, secretKey, baseURL)`; methods `CreateShippingOrder`, `ShippingDocuments`, `Tracking`, `CancelShippingOrder`; `ErrDocumentNotReady`-style empty results. Sandbox unless `BOXTAL_ENV=production` (fail safe: never spend money by default).
- Env (all optional, Lambda): `BOXTAL_ACCESS_KEY`, `BOXTAL_SECRET_KEY`, `BOXTAL_ENV`, `BOXTAL_OFFER_CODE`, `BOXTAL_FROM_ADDRESS` (JSON override), `BOXTAL_PARCEL` (JSON override).
- Sender default: MyHobbees, 39 Avenue de la Muette, 95520 Osny, FR; email from `MAIL_REPLY_TO` then `MAIL_FROM`. Parcel default 30x23x10 cm, 0.9 kg, declared value = order amount.
- Route `createOrderLabel`: create the Boxtal order, store its id in `orders.easypost_shipment_id` (column REUSED, documented by migration 024 `COMMENT ON COLUMN`, no rename = backward safe with the running Lambda), poll the document (a few seconds) then tracking. If the label is not ready, the order id stays stored and a second POST resumes (no second purchase) ; response 409 "Etiquette en cours de generation, reessayez dans quelques instants". If a concurrent request already stored a shipment, cancel the duplicate Boxtal order (best effort) and answer 409.
- Errors: unconfigured -> 409 "Boxtal non configure"; upstream failure -> 502 generic "Could not create label" (unchanged).
- Infra: new optional secrets `boxtal_access_key`, `boxtal_secret_key`, `boxtal_env`, `boxtal_offer_code`, `boxtal_from_address`, `boxtal_parcel`; `easypost_api_key` becomes optional; EasyPost variables/secrets kept (not deleted); Lambda env swaps EASYPOST_* for BOXTAL_*.
- Out of scope (follow-up): #31 automatic purchase at payment (needs recipient phone, confirmed offer code, webhook endpoint, direct-debit billing in prod), #32 tracking display/webhooks, column rename.

## Phases

1. `internal/boxtal` client + httptest tests.
2. Route migration + tests (rewrite orders_test stubs).
3. Infra/CI/env examples, migration 024.
4. aidd_docs/memory (integration, infra, api, architecture, ecosystem, codebase-map, project-brief, database).
