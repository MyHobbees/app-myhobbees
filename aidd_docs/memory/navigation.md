# Navigation

## Routing

- `www-back-office`: `react-router`'s `createBrowserRouter`, routes declared explicitly in one place (`src/router.tsx`); every route but `/login` is nested under `ProtectedRoute`, which redirects to `/login` when `useAuthStore` has no token. `/videos` (nav "Vidéos", group Boutique) hosts `VideoUploader` (`src/components/video-uploader.tsx`: file pick, client-side type/size check, XHR PUT with progress bar, multipart part by part, retry creating a fresh asset, signed preview once ready); #68 reuses the component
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
- Cart (#115, #120): signed HttpOnly cookie `mh_cart` (`app/lib/cart.server.ts`, secret `CART_COOKIE_SECRET`) holding `{lines:[{box_plan_id, quantity}], subscription_plan_id}` (legacy array cookies still parse), max 10 lines, quantity 1 to 10, at most one subscription, pure helpers in `app/lib/cart.ts`. Box cards Crochet/Couture/Peinture on `/collections/all` map to API themes `crochet`/`couture`/`peinture` (`boxPlansForTheme`) and show a level selector (`BoxLevelPurchase`: one radio per active level with its price, only levels returned by `GET /v1/box-plans/public`) plus "Ajouter au panier" (`AddToCartButton`, fetcher posting `intent=add` and the chosen `box_plan_id` to `/panier`); a theme without an active plan keeps "Préviens-moi". The "Toutes les box disponibles" grid is gone. `/panier` (`app/routes/panier.tsx`, noindex) has a pink header band with wavy edge and a Panier / Paiement / Confirmation step indicator, one card per line (icon tile, badge "THEME · NIVEAU N", quantity stepper, line total, delete), reassurance chips, and a "Récapitulatif" card (sous-total, livraison calculée au paiement, total, "Payer X €", "Paiement sécurisé par Stripe", "Continuer mes achats"). Live prices come from the public plan endpoints; unknown plans are dropped from the cookie. "Payer" (`intent=pay`) posts `{type:"cart", items, subscription_plan_id?}` to `POST /v1/checkout/session` (`items` may be empty only with a subscription) and redirects to Stripe. `/commande-succes` clears the cookie
- Subscription offers: `box-creative` = kind `box`, `box-app` = kind `box_app`, `app-only` = kind `app_only`, price and availability from `GET /v1/subscription-plans/public` (`app/lib/offerPurchase.server.ts`). In ON mode with an active plan the CTA is "Ajouter au panier" (`AddSubscriptionButton`, fetcher posting `intent=add_subscription` and `subscription_plan_id` to `/panier`); the cart holds at most one subscription, a second one replaces it and the button shows a notice; the cart page shows it as a line (kind label, price per month, no stepper, removable via `intent=remove_subscription`) and the summary adds "Puis X € par mois". Without an active plan (or API down) the page behaves as OFF. No theme or box choice on offer pages
- Checkout: `app/routes/checkout.tsx` is a legacy direct-subscription endpoint (`{type:"subscription", subscription_plan_id}`), no longer linked from the offer pages; success and cancel land on `/commande-succes` and `/commande-annulee`
