import {data, Form, Link, redirect, useFetcher, useLoaderData} from 'react-router';
import {Minus, Plus, Trash2} from 'lucide-react';
import type {Route} from './+types/panier';
import {EditorialHero} from '~/components/EditorialHero';
import {
  addToCart,
  CART_MAX_QUANTITY,
  cartTotalCents,
  removeFromCart,
  setCartQuantity,
  type CartLine,
} from '~/lib/cart';
import {readCart, serializeCart} from '~/lib/cart.server';
import {createCheckoutSession, fetchCheckoutEnabled} from '~/lib/checkout';
import {apiBaseUrl} from '~/lib/env';
import {
  fetchPublicBoxPlans,
  formatPrice,
  THEME_LABELS,
  type BoxPlan,
} from '~/lib/plans';

export const meta: Route.MetaFunction = () => [
  {title: 'Mon panier | My Hobbees'},
  {name: 'robots', content: 'noindex'},
];

async function requireCheckoutEnabled() {
  if (!(await fetchCheckoutEnabled(apiBaseUrl()))) {
    throw data('Not found', {status: 404});
  }
}

function plansById(plans: readonly BoxPlan[]): Map<number, BoxPlan> {
  return new Map(plans.map((plan) => [plan.id, plan]));
}

function positiveInt(value: FormDataEntryValue | null): number | null {
  const parsed = Number(value);
  return Number.isInteger(parsed) && parsed > 0 ? parsed : null;
}

export async function loader({request}: Route.LoaderArgs) {
  await requireCheckoutEnabled();
  const lines = await readCart(request);
  if (lines.length === 0) return {state: 'empty' as const};

  const result = await fetchPublicBoxPlans(apiBaseUrl(), true);
  if (!result.ok) return {state: 'unavailable' as const};

  const known = plansById(result.plans);
  const items = lines.flatMap((line) => {
    const plan = known.get(line.box_plan_id);
    return plan ? [{plan, quantity: line.quantity}] : [];
  });
  if (items.length === 0) return {state: 'empty' as const};

  const prices = new Map(result.plans.map((plan) => [plan.id, plan.priceCents]));
  return {
    state: 'ready' as const,
    items,
    totalCents: cartTotalCents(lines, prices),
  };
}

export async function action({request}: Route.ActionArgs) {
  await requireCheckoutEnabled();
  const form = await request.formData();
  const intent = form.get('intent');
  const lines = await readCart(request);

  if (intent === 'pay') {
    const result = await fetchPublicBoxPlans(apiBaseUrl(), true);
    if (!result.ok) return data({ok: false}, {status: 502});
    const known = plansById(result.plans);
    const items = lines.filter((line) => known.has(line.box_plan_id));
    if (items.length === 0) return redirect('/panier');
    const url = await createCheckoutSession(apiBaseUrl(), {type: 'cart', items});
    if (!url) return data({ok: false}, {status: 502});
    return redirect(url);
  }

  const boxPlanId = positiveInt(form.get('box_plan_id'));
  if (!boxPlanId) return data({ok: false}, {status: 400});

  let next: CartLine[];
  let status: 'added' | 'full' | 'updated' = 'updated';
  if (intent === 'add') {
    const result = addToCart(lines, boxPlanId);
    next = result.lines;
    status = result.status;
  } else if (intent === 'increase' || intent === 'decrease') {
    const current = lines.find((line) => line.box_plan_id === boxPlanId);
    if (!current) return data({ok: false}, {status: 400});
    const delta = intent === 'increase' ? 1 : -1;
    next = setCartQuantity(lines, boxPlanId, current.quantity + delta);
  } else if (intent === 'remove') {
    next = removeFromCart(lines, boxPlanId);
  } else {
    return data({ok: false}, {status: 400});
  }

  return data(
    {ok: status !== 'full', status},
    {headers: {'Set-Cookie': await serializeCart(next)}},
  );
}

export default function Panier() {
  const cart = useLoaderData<typeof loader>();

  return (
    <article className="editorial-page basket-page" aria-labelledby="cart-title">
      <EditorialHero
        description="Retrouve ici les box que tu as choisies, ajuste les quantités et paie en une fois."
        headingId="cart-title"
        title="Mon panier"
        tone="blush"
      />
      <section className="page-width basket-section">
        {cart.state === 'ready' ? (
          <CartContents items={cart.items} totalCents={cart.totalCents} />
        ) : cart.state === 'unavailable' ? (
          <p className="basket-message" role="status">
            Le panier n’est pas disponible pour le moment. Réessaie dans
            quelques instants.
          </p>
        ) : (
          <div className="basket-message" role="status">
            <p>Ton panier est vide.</p>
            <Link className="button button-primary" to="/collections/all">
              Découvrir nos box
            </Link>
          </div>
        )}
      </section>
    </article>
  );
}

function CartContents({
  items,
  totalCents,
}: {
  items: {plan: BoxPlan; quantity: number}[];
  totalCents: number;
}) {
  return (
    <div className="basket-layout">
      <ul className="basket-lines">
        {items.map(({plan, quantity}) => (
          <CartLineItem key={plan.id} plan={plan} quantity={quantity} />
        ))}
      </ul>
      <section className="basket-summary" aria-labelledby="basket-summary-title">
        <h2 id="basket-summary-title">Récapitulatif</h2>
        <p className="basket-total">
          <span>Total</span>
          <strong>{formatPrice(totalCents)}</strong>
        </p>
        <Form action="/panier" method="post">
          <input name="intent" type="hidden" value="pay" />
          <button className="button button-primary basket-pay" type="submit">
            Payer
          </button>
        </Form>
        <p className="offer-note">Paiement sécurisé par Stripe.</p>
        <Link className="basket-continue" to="/collections/all">
          Continuer mes achats
        </Link>
      </section>
    </div>
  );
}

function CartLineItem({plan, quantity}: {plan: BoxPlan; quantity: number}) {
  const fetcher = useFetcher();
  const pendingIntent = fetcher.formData?.get('intent');
  const shownQuantity =
    pendingIntent === 'increase'
      ? Math.min(quantity + 1, CART_MAX_QUANTITY)
      : pendingIntent === 'decrease'
        ? Math.max(quantity - 1, 1)
        : quantity;

  return (
    <li className="basket-line">
      <div className="basket-line-info">
        <span className="product-badge">
          {THEME_LABELS[plan.theme]} · Niveau {plan.level}
        </span>
        <h3>{plan.name}</h3>
        <p className="basket-line-unit">{formatPrice(plan.priceCents)} l’unité</p>
      </div>
      <fetcher.Form action="/panier" className="basket-line-controls" method="post">
        <input name="box_plan_id" type="hidden" value={plan.id} />
        <div className="basket-quantity" role="group" aria-label={`Quantité ${plan.name}`}>
          <button
            aria-label={`Retirer une unité de ${plan.name}`}
            disabled={quantity <= 1}
            name="intent"
            type="submit"
            value="decrease"
          >
            <Minus aria-hidden="true" />
          </button>
          <output aria-live="polite">{shownQuantity}</output>
          <button
            aria-label={`Ajouter une unité de ${plan.name}`}
            disabled={quantity >= CART_MAX_QUANTITY}
            name="intent"
            type="submit"
            value="increase"
          >
            <Plus aria-hidden="true" />
          </button>
        </div>
        <p className="basket-line-total">
          {formatPrice(plan.priceCents * shownQuantity)}
        </p>
        <button
          aria-label={`Supprimer ${plan.name}`}
          className="basket-remove"
          name="intent"
          type="submit"
          value="remove"
        >
          <Trash2 aria-hidden="true" />
        </button>
      </fetcher.Form>
    </li>
  );
}
