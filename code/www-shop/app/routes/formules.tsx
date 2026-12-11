import {useState} from 'react';
import {useLoaderData} from 'react-router';
import type {Route} from './+types/formules';
import {CheckoutButton} from '~/components/CheckoutButton';
import {EditorialHero} from '~/components/EditorialHero';
import {fetchCheckoutEnabled} from '~/lib/checkout';
import {apiBaseUrl} from '~/lib/env';
import {capture} from '~/lib/posthog';
import {
  fetchPublicBoxPlans,
  fetchPublicSubscriptionPlans,
  formatPrice,
  PLAN_THEMES,
  THEME_LABELS,
  type BoxPlan,
  type PlanTheme,
  type SubscriptionPlan,
} from '~/lib/plans';

const TITLE = 'Choisir ma formule | My Hobbees';
const DESCRIPTION =
  'Une box créative à l’unité ou un abonnement mensuel : choisis la formule My Hobbees qui te correspond.';

export const meta: Route.MetaFunction = ({data}) => [
  {title: TITLE},
  {name: 'description', content: DESCRIPTION},
  ...(data?.checkoutEnabled ? [] : [{name: 'robots', content: 'noindex'}]),
];

export async function loader() {
  const baseUrl = apiBaseUrl();
  const enabled = await fetchCheckoutEnabled(baseUrl);
  const [boxPlans, subscriptionPlans] = await Promise.all([
    fetchPublicBoxPlans(baseUrl, enabled),
    fetchPublicSubscriptionPlans(baseUrl, enabled),
  ]);

  return {
    checkoutEnabled: enabled,
    boxPlans: boxPlans.ok ? boxPlans.plans : null,
    subscriptionPlan: subscriptionPlans.ok
      ? (subscriptionPlans.plans[0] ?? undefined)
      : null,
  };
}

export default function Formules() {
  const {boxPlans, subscriptionPlan} = useLoaderData<typeof loader>();

  return (
    <article className="editorial-page plans-page" aria-labelledby="plans-title">
      <EditorialHero
        description="Reçois une box à l’unité, ou laisse-toi surprendre chaque mois avec l’abonnement."
        headingId="plans-title"
        title="Choisis ta formule"
        tone="blush"
      />
      <section
        aria-labelledby="plans-unit-title"
        className="page-width plans-section"
      >
        <div className="section-heading">
          <h2 id="plans-unit-title">À l’unité</h2>
          <p>Une box créative avec le matériel et le guide pas à pas.</p>
        </div>
        <BoxPlansList plans={boxPlans} />
      </section>
      <section
        aria-labelledby="plans-subscription-title"
        className="page-width plans-section"
      >
        <div className="section-heading">
          <h2 id="plans-subscription-title">Abonnement</h2>
          <p>Une nouvelle box créative chaque mois, chez toi.</p>
        </div>
        <SubscriptionCard plan={subscriptionPlan} />
      </section>
    </article>
  );
}

function PlansMessage({children}: {children: string}) {
  return (
    <p className="plans-message" role="status">
      {children}
    </p>
  );
}

function BoxPlansList({plans}: {plans: BoxPlan[] | null}) {
  if (plans === null) {
    return (
      <PlansMessage>
        Les box à l’unité ne sont pas disponibles pour le moment. Réessaie dans
        quelques instants.
      </PlansMessage>
    );
  }
  if (plans.length === 0) {
    return (
      <PlansMessage>
        Les box à l’unité arrivent bientôt. Reviens vite !
      </PlansMessage>
    );
  }
  return (
    <div className="products-grid">
      {plans.map((plan) => (
        <article
          aria-labelledby={`plan-${plan.slug}-title`}
          className="product-item"
          key={plan.id}
        >
          <div className="product-item-content">
            <span className="product-badge">
              {THEME_LABELS[plan.theme]} · Niveau {plan.level}
            </span>
            <h3 id={`plan-${plan.slug}-title`}>{plan.name}</h3>
            {plan.description ? <p>{plan.description}</p> : null}
            <p className="product-item-price">{formatPrice(plan.priceCents)}</p>
            <CheckoutButton
              checkout={{type: 'one_off', boxPlanId: plan.id}}
              className="button button-primary product-item-cta"
              onClick={() =>
                capture('plan_cta_click', {
                  kind: 'box',
                  slug: plan.slug,
                  checkout: true,
                })
              }
            >
              Acheter
            </CheckoutButton>
          </div>
        </article>
      ))}
    </div>
  );
}

function SubscriptionCard({plan}: {plan: SubscriptionPlan | null | undefined}) {
  const [themed, setThemed] = useState(false);
  const [theme, setTheme] = useState<PlanTheme>(PLAN_THEMES[0]);

  if (plan === null) {
    return (
      <PlansMessage>
        L’abonnement n’est pas disponible pour le moment. Réessaie dans
        quelques instants.
      </PlansMessage>
    );
  }
  if (plan === undefined) {
    return (
      <PlansMessage>L’abonnement arrive bientôt. Reviens vite !</PlansMessage>
    );
  }

  const choice = {theme: themed ? theme : null};

  return (
    <div className="plans-subscription product-item">
      <div className="product-item-content">
        <h3>{plan.name}</h3>
        <p className="product-item-price">
          {formatPrice(plan.priceCents)} / mois
        </p>
        <p>Le prix est le même, avec ou sans choix du thème.</p>
        <fieldset className="plans-choice">
          <legend>Comment veux-tu recevoir tes box ?</legend>
          <label className="plans-choice-option">
            <input
              checked={!themed}
              name="subscription-mode"
              onChange={() => setThemed(false)}
              type="radio"
              value="discovery"
            />
            <strong>Découverte</strong>
            <span>Un thème surprise chaque mois.</span>
          </label>
          <label className="plans-choice-option">
            <input
              checked={themed}
              name="subscription-mode"
              onChange={() => setThemed(true)}
              type="radio"
              value="theme"
            />
            <strong>Choisir un thème</strong>
            <span>
              Ton niveau progresse automatiquement mois après mois, jusqu’au
              niveau 3.
            </span>
          </label>
        </fieldset>
        {themed ? (
          <fieldset className="plans-choice plans-themes">
            <legend>Ton thème</legend>
            {PLAN_THEMES.map((item) => (
              <label className="plans-theme-option" key={item}>
                <input
                  checked={theme === item}
                  name="subscription-theme"
                  onChange={() => setTheme(item)}
                  type="radio"
                  value={item}
                />
                <span>{THEME_LABELS[item]}</span>
              </label>
            ))}
          </fieldset>
        ) : null}
        <CheckoutButton
          checkout={{type: 'subscription', theme: choice.theme}}
          className="button button-primary product-item-cta"
          onClick={() =>
            capture('plan_cta_click', {
              kind: 'subscription',
              theme: choice.theme,
              checkout: true,
            })
          }
        >
          Acheter
        </CheckoutButton>
      </div>
    </div>
  );
}
