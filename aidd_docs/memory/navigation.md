# Navigation

## Routing

- `www-back-office`: `react-router`'s `createBrowserRouter`, routes declared explicitly in one place (`src/router.tsx`); every route but `/login` is nested under `ProtectedRoute`, which redirects to `/login` when `useAuthStore` has no token
- `www-shop`: React Router 7 file-based routes under `app/routes` (`@react-router/fs-routes` + the Hydrogen preset), dot-segment nesting (`account.orders.$id.tsx`), trailing-underscore to opt out of parent layout (`abonnements_.box-creative.tsx`), `$.tsx` as the catch-all

## Structure

```mermaid
flowchart LR
    subgraph BackOffice[www-back-office, behind login]
        Dashboard --> Orders --> OrderDetail
        Dashboard --> BoxPlans
        Dashboard --> SubscriptionPlans
        Dashboard --> Customers --> CustomerDetail
        Dashboard --> ShopifyStatus
        Dashboard --> DevTools
    end
    subgraph Shop[www-shop]
        Home --> Collections["collections/all, Nos boxs — local data, not Shopify"]
        Home --> Abonnements["abonnements (box-creative, box-app)"]
        Home --> MePrevenir["me-prevenir, fake-door lead capture"]
        Home --> Formules["formules, plan selection (noindex, not linked yet)"]
        Formules --> MePrevenir
        Home --> Cart
        Home --> Blogs
    end
```

## Plan selection page (`/formules`)

- `www-shop` `app/routes/formules.tsx`: loader calls the public plan endpoints (`app/lib/plans.ts`, server-side, `API_BASE_URL`, 5 s timeout); box plans à l'unité plus one subscription card with "Découverte" (default) or "Choisir un thème" (crochet/tricot/broderie/macramé)
- States: API error or unreachable => per-section "pas disponible" message; no active plan => per-section "bientôt disponible"; the two sections fail independently
- Fake-door: `CHECKOUT_ENABLED = false` in `app/lib/plans.ts`; CTAs read "Me prévenir" and go to `/me-prevenir` (subscription: `?offer=box-creative&theme=<theme>`; `/me-prevenir` ignores `theme` for now, so the chosen theme is not stored on the lead). The page is `noindex` and absent from the header, sitemap and footer until checkout opens
- Where #27 plugs in: flip `CHECKOUT_ENABLED`, then make `boxPlanCheckoutTarget` / `subscriptionCheckoutTarget` in `app/lib/plans.ts` start Stripe Checkout with the plan `id` (and chosen `theme`, or none for Découverte); add the nav link when #36 opens sales
