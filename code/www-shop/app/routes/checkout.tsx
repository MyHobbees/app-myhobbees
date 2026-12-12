import {data, Link, redirect} from 'react-router';
import type {Route} from './+types/checkout';
import {createCheckoutSession, fetchCheckoutEnabled} from '~/lib/checkout';
import {apiBaseUrl} from '~/lib/env';

export const meta: Route.MetaFunction = () => [
  {title: 'Paiement | My Hobbees'},
  {name: 'robots', content: 'noindex'},
];

function parseSubscriptionPlanId(form: FormData): number | null {
  if (form.get('type') !== 'subscription') return null;
  const id = Number(form.get('subscription_plan_id'));
  return Number.isInteger(id) && id > 0 ? id : null;
}

export async function action({request}: Route.ActionArgs) {
  if (!(await fetchCheckoutEnabled(apiBaseUrl()))) {
    return data({ok: false}, {status: 503});
  }

  const subscriptionPlanId = parseSubscriptionPlanId(await request.formData());
  if (!subscriptionPlanId) {
    return data({ok: false}, {status: 400});
  }

  const url = await createCheckoutSession(apiBaseUrl(), {
    type: 'subscription',
    subscriptionPlanId,
  });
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
