import {
  data,
  Form,
  Link,
  redirect,
  useActionData,
  useFetcher,
  useLoaderData,
} from 'react-router';
import {
  ArrowLeft,
  ArrowRight,
  Lock,
  Minus,
  Package,
  Plus,
  RefreshCw,
  Trash2,
  Truck,
} from 'lucide-react';
import type {Route} from './+types/panier';
import {BoxIllustration} from '~/components/BoxIllustration';
import {
  addSubscriptionToCart,
  addToCart,
  CART_MAX_QUANTITY,
  cartCount,
  cartTotalCents,
  isCartEmpty,
  removeFromCart,
  setCartQuantity,
  type Cart,
} from '~/lib/cart';
import {readCart, serializeCart} from '~/lib/cart.server';
import {createCheckoutSession, fetchCheckoutEnabled} from '~/lib/checkout';
import {apiBaseUrl} from '~/lib/env';
import {
  fetchPublicBoxPlans,
  fetchPublicSubscriptionPlans,
  formatPrice,
  SUBSCRIPTION_KIND_LABELS,
  THEME_LABELS,
  type BoxPlan,
  type SubscriptionPlan,
} from '~/lib/plans';
import {BOXES, type BoxSlug} from '~/lib/boxes';

export const meta: Route.MetaFunction = () => [
  {title: 'Mon panier | My Hobbees'},
  {name: 'robots', content: 'noindex'},
];

async function requireCheckoutEnabled() {
  if (!(await fetchCheckoutEnabled(apiBaseUrl()))) {
    throw data('Not found', {status: 404});
  }
}

const PAY_ERROR = 'Le paiement n’a pas pu démarrer. Réessaie dans quelques instants.';

function byId<T extends {id: number}>(plans: readonly T[]): Map<number, T> {
  return new Map(plans.map((plan) => [plan.id, plan]));
}

function positiveInt(value: FormDataEntryValue | null): number | null {
  const parsed = Number(value);
  return Number.isInteger(parsed) && parsed > 0 ? parsed : null;
}

function isBoxSlug(value: string): value is BoxSlug {
  return value in BOXES;
}

export async function loader({request}: Route.LoaderArgs) {
  await requireCheckoutEnabled();
  const cart = await readCart(request);
  if (isCartEmpty(cart)) return {state: 'empty' as const};

  const [boxes, subscriptions] = await Promise.all([
    cart.lines.length > 0
      ? fetchPublicBoxPlans(apiBaseUrl(), true)
      : Promise.resolve({ok: true as const, plans: [] as BoxPlan[]}),
    cart.subscriptionPlanId !== null
      ? fetchPublicSubscriptionPlans(apiBaseUrl(), true)
      : Promise.resolve({ok: true as const, plans: [] as SubscriptionPlan[]}),
  ]);
  if (!boxes.ok || !subscriptions.ok) return {state: 'unavailable' as const};

  const knownBoxes = byId(boxes.plans);
  const items = cart.lines.flatMap((line) => {
    const plan = knownBoxes.get(line.box_plan_id);
    return plan ? [{plan, quantity: line.quantity}] : [];
  });
  const subscription =
    subscriptions.plans.find((plan) => plan.id === cart.subscriptionPlanId) ??
    null;
  const kept: Cart = {
    lines: cart.lines.filter((line) => knownBoxes.has(line.box_plan_id)),
    subscriptionPlanId: subscription?.id ?? null,
  };
  const changed =
    kept.lines.length !== cart.lines.length ||
    kept.subscriptionPlanId !== cart.subscriptionPlanId;
  const headers = changed
    ? {'Set-Cookie': await serializeCart(kept)}
    : undefined;
  if (items.length === 0 && !subscription) {
    return data({state: 'empty' as const}, {headers});
  }

  const prices = new Map(boxes.plans.map((plan) => [plan.id, plan.priceCents]));
  return data(
    {
      state: 'ready' as const,
      items,
      subscription,
      count: cartCount(kept),
      boxesCents: cartTotalCents(kept.lines, prices),
    },
    {headers},
  );
}

export async function action({request}: Route.ActionArgs) {
  if (!(await fetchCheckoutEnabled(apiBaseUrl()))) {
    return data({ok: false, error: PAY_ERROR}, {status: 503});
  }
  const form = await request.formData();
  const intent = form.get('intent');
  const cart = await readCart(request);

  if (intent === 'pay') {
    const [boxes, subscriptions] = await Promise.all([
      cart.lines.length > 0
        ? fetchPublicBoxPlans(apiBaseUrl(), true)
        : Promise.resolve({ok: true as const, plans: [] as BoxPlan[]}),
      cart.subscriptionPlanId !== null
        ? fetchPublicSubscriptionPlans(apiBaseUrl(), true)
        : Promise.resolve({ok: true as const, plans: [] as SubscriptionPlan[]}),
    ]);
    if (!boxes.ok || !subscriptions.ok) {
      return data({ok: false, error: PAY_ERROR}, {status: 502});
    }
    const knownBoxes = byId(boxes.plans);
    const items = cart.lines.filter((line) => knownBoxes.has(line.box_plan_id));
    const subscriptionPlanId = subscriptions.plans.some(
      (plan) => plan.id === cart.subscriptionPlanId,
    )
      ? cart.subscriptionPlanId
      : null;
    if (items.length === 0 && subscriptionPlanId === null) {
      return redirect('/panier');
    }
    const url = await createCheckoutSession(apiBaseUrl(), {
      type: 'cart',
      items,
      subscriptionPlanId,
    });
    if (!url) return data({ok: false, error: PAY_ERROR}, {status: 502});
    return redirect(url);
  }

  if (intent === 'add_subscription' || intent === 'remove_subscription') {
    let next = cart;
    let status: 'added' | 'replaced' | 'unchanged' | 'removed' = 'removed';
    if (intent === 'add_subscription') {
      const planId = positiveInt(form.get('subscription_plan_id'));
      if (!planId) return data({ok: false}, {status: 400});
      const plans = await fetchPublicSubscriptionPlans(apiBaseUrl(), true);
      if (!plans.ok || !plans.plans.some((plan) => plan.id === planId)) {
        return data({ok: false}, {status: 404});
      }
      const result = addSubscriptionToCart(cart, planId);
      next = result.cart;
      status = result.status;
    } else {
      next = {...cart, subscriptionPlanId: null};
    }
    return data(
      {ok: true, status},
      {headers: {'Set-Cookie': await serializeCart(next)}},
    );
  }

  const boxPlanId = positiveInt(form.get('box_plan_id'));
  if (!boxPlanId) return data({ok: false}, {status: 400});

  let lines = cart.lines;
  let status: 'added' | 'full' | 'max' | 'updated' = 'updated';
  if (intent === 'add') {
    const plans = await fetchPublicBoxPlans(apiBaseUrl(), true);
    if (!plans.ok || !plans.plans.some((plan) => plan.id === boxPlanId)) {
      return data({ok: false}, {status: 404});
    }
    const result = addToCart(lines, boxPlanId);
    lines = result.lines;
    status = result.status;
  } else if (intent === 'increase' || intent === 'decrease') {
    const current = lines.find((line) => line.box_plan_id === boxPlanId);
    if (!current) return data({ok: false}, {status: 400});
    const delta = intent === 'increase' ? 1 : -1;
    lines = setCartQuantity(lines, boxPlanId, current.quantity + delta);
  } else if (intent === 'remove') {
    lines = removeFromCart(lines, boxPlanId);
  } else {
    return data({ok: false}, {status: 400});
  }

  return data(
    {ok: status !== 'full' && status !== 'max', status},
    {headers: {'Set-Cookie': await serializeCart({...cart, lines})}},
  );
}

const STEPS = ['Panier', 'Paiement', 'Confirmation'] as const;

const CHIPS = [
  {icon: Package, label: 'Matériel et guide inclus dans chaque box'},
  {icon: Truck, label: 'Livraison suivie à domicile'},
  {icon: Lock, label: 'Paiement 100 % sécurisé'},
] as const;

function articlesLabel(count: number): string {
  return `${count} ${count > 1 ? 'articles' : 'article'}`;
}

export default function Panier() {
  const cart = useLoaderData<typeof loader>();
  const actionData = useActionData<typeof action>();
  const error =
    actionData && 'error' in actionData ? (actionData.error as string) : null;

  return (
    <article className="basket-page" aria-labelledby="basket-title">
      <header className="basket-hero">
        <div className="page-width basket-hero-inner">
          <div className="basket-hero-copy">
            {cart.state === 'ready' ? (
              <p className="basket-eyebrow">{articlesLabel(cart.count)}</p>
            ) : null}
            <h1 id="basket-title">Mon panier</h1>
            <p>
              {cart.state === 'ready' && cart.items.length === 0
                ? 'Retrouve ici ton abonnement et paie en une fois.'
                : 'Retrouve ici les box que tu as choisies, ajuste les quantités et paie en une fois.'}
            </p>
          </div>
          <ol className="basket-steps" aria-label="Étapes de la commande">
            {STEPS.map((label, index) => (
              <li
                aria-current={index === 0 ? 'step' : undefined}
                className="basket-step"
                key={label}
              >
                <span aria-hidden="true" className="basket-step-number">
                  {index + 1}
                </span>
                {label}
              </li>
            ))}
          </ol>
        </div>
      </header>
      <section className="page-width basket-section">
        {cart.state === 'ready' ? (
          <CartContents
            boxesCents={cart.boxesCents}
            count={cart.count}
            error={error}
            items={cart.items}
            subscription={cart.subscription}
          />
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
  boxesCents,
  count,
  error,
  items,
  subscription,
}: {
  boxesCents: number;
  count: number;
  error: string | null;
  items: {plan: BoxPlan; quantity: number}[];
  subscription: SubscriptionPlan | null;
}) {
  const totalCents = boxesCents + (subscription?.priceCents ?? 0);

  return (
    <div className="basket-layout">
      <div className="basket-main">
        <ul className="basket-lines">
          {subscription ? <SubscriptionLineItem plan={subscription} /> : null}
          {items.map(({plan, quantity}) => (
            <CartLineItem key={plan.id} plan={plan} quantity={quantity} />
          ))}
        </ul>
        {items.length > 0 ? (
          <ul className="basket-chips">
            {CHIPS.map(({icon: Icon, label}) => (
              <li className="basket-chip" key={label}>
                <span aria-hidden="true" className="basket-chip-icon">
                  <Icon />
                </span>
                {label}
              </li>
            ))}
          </ul>
        ) : null}
      </div>
      <section className="basket-summary" aria-labelledby="basket-summary-title">
        <h2 id="basket-summary-title">Récapitulatif</h2>
        <dl className="basket-summary-rows">
          <div>
            <dt>Sous-total ({articlesLabel(count)})</dt>
            <dd>{formatPrice(totalCents)}</dd>
          </div>
          {items.length > 0 ? (
            <div>
              <dt>Livraison</dt>
              <dd className="basket-summary-muted">Calculée au paiement</dd>
            </div>
          ) : null}
        </dl>
        <p className="basket-total">
          <span>Total</span>
          <strong>{formatPrice(totalCents)}</strong>
        </p>
        {subscription ? (
          <p className="basket-recurring">
            Puis {formatPrice(subscription.priceCents)} par mois pour ton
            abonnement.
          </p>
        ) : null}
        <Form action="/panier" method="post">
          <input name="intent" type="hidden" value="pay" />
          <button className="button button-primary basket-pay" type="submit">
            Payer {formatPrice(totalCents)}
            <ArrowRight aria-hidden="true" />
          </button>
        </Form>
        {error ? (
          <p className="basket-error" role="alert">
            {error}
          </p>
        ) : null}
        <p className="basket-secure">
          <Lock aria-hidden="true" />
          Paiement sécurisé par Stripe
        </p>
        <Link className="basket-continue" to="/collections/all">
          <ArrowLeft aria-hidden="true" />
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
      <div className="basket-tile">
        {isBoxSlug(plan.theme) ? (
          <BoxIllustration craft={plan.theme} />
        ) : (
          <Package aria-hidden="true" />
        )}
      </div>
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

function SubscriptionLineItem({plan}: {plan: SubscriptionPlan}) {
  const fetcher = useFetcher();

  return (
    <li className="basket-line basket-line--subscription">
      <div className="basket-tile basket-tile--subscription">
        <RefreshCw aria-hidden="true" />
      </div>
      <div className="basket-line-info">
        <span className="product-badge">
          Abonnement · {SUBSCRIPTION_KIND_LABELS[plan.kind]}
        </span>
        <h3>{plan.name}</h3>
        <p className="basket-line-unit">{formatPrice(plan.priceCents)} par mois</p>
      </div>
      <fetcher.Form action="/panier" className="basket-line-controls" method="post">
        <p className="basket-line-total">
          {formatPrice(plan.priceCents)} / mois
        </p>
        <button
          aria-label={`Supprimer ${plan.name}`}
          className="basket-remove"
          name="intent"
          type="submit"
          value="remove_subscription"
        >
          <Trash2 aria-hidden="true" />
        </button>
      </fetcher.Form>
    </li>
  );
}
