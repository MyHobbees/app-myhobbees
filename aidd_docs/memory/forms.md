# Forms

## Approach

- No form or validation library anywhere in the web frontends: plain controlled inputs via React `useState`, native HTML `required`/`type` validation
- `www-shop` has no customer-account forms: checkout is a `POST /checkout` action that asks the API for a Stripe Checkout Session and redirects to it, and payment details are entered on Stripe's hosted page

## Conventions

- Submission: a local `loading` state guards the submit handler, wrapped in try/catch
- Errors: surfaced inline, e.g. `www-back-office`'s `LoginPage` renders the caught error in a `<Alert variant="destructive">` — see `src/pages/login.tsx`
