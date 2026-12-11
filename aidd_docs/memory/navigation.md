# Navigation

## Routing

- `www-back-office`: `react-router`'s `createBrowserRouter`, routes declared explicitly in one place (`src/router.tsx`); every route but `/login` is nested under `ProtectedRoute`, which redirects to `/login` when `useAuthStore` has no token
- `www-shop`: React Router 7 file-based routes under `app/routes` (`@react-router/fs-routes`), dot-segment nesting (`policies.$handle.tsx`), trailing-underscore to opt out of parent layout (`abonnements_.box-creative.tsx`), `$.tsx` as the catch-all

## Structure

```mermaid
flowchart LR
    subgraph BackOffice[www-back-office, behind login]
        Dashboard --> Orders --> OrderDetail
        Dashboard --> BoxPlans
        Dashboard --> SubscriptionPlans
        Dashboard --> Customers --> CustomerDetail
        Dashboard --> DevTools
    end
    subgraph Shop[www-shop]
        Home --> Collections["collections/all, Nos boxs — local data"]
        Home --> Abonnements["abonnements (box-creative, box-app)"]
        Home --> MePrevenir["me-prevenir, fake-door lead capture"]
        Home --> Formules["formules, plan selection (noindex, not linked yet)"]
        Formules --> MePrevenir
        Home --> Policies["policies, local legal pages"]
        Formules --> StripeCheckout["checkout, Stripe Checkout (CHECKOUT_ENABLED)"]
        StripeCheckout --> Succes[commande-succes]
        StripeCheckout --> Annulee[commande-annulee]
    end
```

## Plan selection page (`/formules`)

- `www-shop` `app/routes/formules.tsx`: loader calls the public plan endpoints (`app/lib/plans.ts`, server-side, `API_BASE_URL`, 5 s timeout); box plans à l'unité plus one subscription card with "Découverte" (default) or "Choisir un thème" (crochet/tricot/broderie/macramé)
- States: API error or unreachable => per-section "pas disponible" message; no active plan => per-section "bientôt disponible"; the two sections fail independently
- Fake-door (default, `CHECKOUT_ENABLED` unset): CTAs read "Me prévenir" and go to `/me-prevenir` (subscription: `?offer=box-creative&theme=<theme>`; `/me-prevenir` ignores `theme` for now, so the chosen theme is not stored on the lead). The page is `noindex` and absent from the header, sitemap and footer until checkout opens
- Checkout: when the `CHECKOUT_ENABLED` env var is `"true"`, the CTAs post to `/checkout` (`app/routes/checkout.tsx`, `app/lib/checkout.ts`), which calls `POST /v1/checkout/session` with the plan `id` (and chosen `theme`, or none for Découverte) and redirects to Stripe Checkout; success and cancel land on `/commande-succes` and `/commande-annulee`
