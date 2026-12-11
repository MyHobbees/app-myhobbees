import {data, Link, redirect} from 'react-router';
import type {Route} from './+types/checkout';
import {
  createCheckoutSession,
  fetchCheckoutEnabled,
  type CheckoutRequest,
} from '~/lib/checkout';
import {apiBaseUrl} from '~/lib/env';
import {PLAN_THEMES, type PlanTheme} from '~/lib/plans';

export const meta: Route.MetaFunction = () => [
  {title: 'Paiement | My Hobbees'},
  {name: 'robots', content: 'noindex'},
];

function parseCheckoutRequest(form: FormData): CheckoutRequest | null {
  const type = form.get('type');
  if (type === 'one_off') {
    const boxPlanId = Number(form.get('box_plan_id'));
    return Number.isInteger(boxPlanId) && boxPlanId > 0
      ? {type, boxPlanId}
      : null;
  }
  if (type === 'subscription') {
    const theme = form.get('theme');
    if (theme === null || theme === '') return {type, theme: null};
    return PLAN_THEMES.includes(theme as PlanTheme)
      ? {type, theme: theme as PlanTheme}
      : null;
  }
  return null;
}

export async function action({request}: Route.ActionArgs) {
  if (!(await fetchCheckoutEnabled(apiBaseUrl()))) {
    return data({ok: false}, {status: 503});
  }

  const checkout = parseCheckoutRequest(await request.formData());
  if (!checkout) {
    return data({ok: false}, {status: 400});
  }

  const url = await createCheckoutSession(apiBaseUrl(), checkout);
  if (!url) {
    return data({ok: false}, {status: 502});
  }

  return redirect(url);
}

export default function Checkout() {
  return (
    <article className="editorial-page" aria-labelledby="checkout-title">
      <section className="page-width editorial-section">
        <div className="notice-callout">
          <div className="inner">
            <h1 id="checkout-title">Paiement indisponible</h1>
            <p>
              Nous n’avons pas pu ouvrir le paiement. Réessaie dans quelques
              instants.
            </p>
            <Link className="button button-primary" to="/abonnements">
              Retour aux abonnements
            </Link>
          </div>
        </div>
      </section>
    </article>
  );
}
