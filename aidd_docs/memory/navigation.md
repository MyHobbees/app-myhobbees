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
        Home --> Abonnements["abonnements (box-creative, box-app, app-only)"]
        Home --> MePrevenir["me-prevenir, fake-door lead capture"]
        Collections --> Panier["panier, cart (checkout ON only)"]
        Panier --> StripeCheckout
        Abonnements --> StripeCheckout
        Home --> Policies["policies, local legal pages"]
        StripeCheckout["Stripe Checkout (checkout_enabled switch)"]
        StripeCheckout --> Succes[commande-succes]
        StripeCheckout --> Annulee[commande-annulee]
    end
```

## Cart and offers (`/panier`, `/abonnements/*`)

- `/formules` is gone (404, no link, not in the sitemap); the all-offers page was replaced by the box listing (`/collections/all`, "Nos box") and the three offer pages
- The shop-wide switch is the `checkout_enabled` DB setting (#108), edited from the back-office "Paiement" page (super-admin, `/checkout-switch`; confirmation dialog when enabling on prd). `www-shop` reads `GET /v1/settings/public` server-side on each request (`fetchCheckoutEnabled` in `app/lib/checkout.ts`, 2.5 s timeout, root loader exposes it via `useCheckoutEnabled()`), fail-closed: any error, timeout or missing `API_BASE_URL` means OFF. The root loader is not revalidated on client navigations, so a flip reaches an open tab only after a reload (checkout and cart POSTs always recheck the flag)
- OFF (default, fake-door): CTAs read "Me prévenir" and go to `/me-prevenir`; no cart button, no buy button, `/panier` answers 404; public plan fetches do not run
- ON: header CTA, home hero and section CTAs read "Nos box" and go to `/collections/all`; home activity cards go to the box listing and offer links to their own `/abonnements/<slug>` page; header (and mobile menu) show a cart link with the item count
- Cart (#115): signed HttpOnly cookie `mh_cart` (`app/lib/cart.server.ts`, secret `CART_COOKIE_SECRET`) holding `[{box_plan_id, quantity}]`, max 10 lines, quantity 1 to 10, pure helpers in `app/lib/cart.ts`. "Ajouter au panier" (`AddToCartButton`, a fetcher posting `intent=add` to `/panier`) appears on a box card only when an active API box plan exists for it (site boxes Crochet/Couture/Peinture are mapped to API themes through `boxPlanForTheme`, lowest level); otherwise the card keeps "Préviens-moi". In ON mode the listing also shows a "Toutes les box disponibles" grid with every other active API box plan (all themes and levels, sorted by theme then level, plans already behind a content card excluded), each with "Ajouter au panier". `/panier` (`app/routes/panier.tsx`, noindex) lists lines with live prices from `GET /v1/box-plans/public`, quantity +/-, remove, total, and "Payer" (`intent=pay`) which posts `{type:"cart", items}` to `POST /v1/checkout/session` and redirects to Stripe. `/commande-succes` clears the cookie
- Subscription offers: `box-creative` = kind `box`, `box-app` = kind `box_app`, `app-only` = kind `app_only`, price and availability from `GET /v1/subscription-plans/public` (`app/lib/offerPurchase.server.ts`). In ON mode with an active plan the CTA is "S'abonner" (`CheckoutButton` posting `type=subscription` and `subscription_plan_id` to `/checkout`); without an active plan (or API down) the page behaves as OFF. No theme or box choice anywhere
- Checkout: `app/routes/checkout.tsx` handles subscriptions only (`{type:"subscription", subscription_plan_id}`); success and cancel land on `/commande-succes` and `/commande-annulee`
