import {Link, useLoaderData} from 'react-router';
import type {Route} from './+types/collections.all';
import {Check} from 'lucide-react';
import {AddToCartButton} from '~/components/AddToCartButton';
import {BoxIllustration} from '~/components/BoxIllustration';
import {EditorialHero} from '~/components/EditorialHero';
import {FaqSection} from '~/components/FaqSection';
import {GeneratedImageNote} from '~/components/GeneratedImageNote';
import {BOX_LIST} from '~/lib/boxes';
import {fetchCheckoutEnabled} from '~/lib/checkout';
import {apiBaseUrl} from '~/lib/env';
import {
  boxPlanForTheme,
  fetchPublicBoxPlans,
  formatPrice,
  sortBoxPlans,
  THEME_LABELS,
  type BoxPlan,
} from '~/lib/plans';
import {capture} from '~/lib/posthog';
import {buildOpenGraphTags, canonicalUrl} from '~/lib/seo';

const TITLE = 'Nos box | My Hobbees';
const DESCRIPTION =
  'Découvre les box créatives My Hobbees à l’unité : le matériel, les outils et le guide pas à pas pour explorer une nouvelle passion.';

export const meta: Route.MetaFunction = ({data}) => {
  return [
    {title: TITLE},
    {name: 'description', content: DESCRIPTION},
    ...(data?.canonicalUrl
      ? [
          {tagName: 'link' as const, rel: 'canonical', href: data.canonicalUrl},
          ...buildOpenGraphTags({
            title: TITLE,
            description: DESCRIPTION,
            url: data.canonicalUrl,
            type: 'website',
          }),
        ]
      : []),
  ];
};

export async function loader({request}: Route.LoaderArgs) {
  const baseUrl = apiBaseUrl();
  const result = await fetchPublicBoxPlans(
    baseUrl,
    await fetchCheckoutEnabled(baseUrl),
  );
  const purchasable: Record<string, {id: number; priceCents: number}> = {};
  if (result.ok) {
    for (const box of BOX_LIST) {
      const plan = boxPlanForTheme(result.plans, box.slug);
      if (plan) purchasable[box.slug] = {id: plan.id, priceCents: plan.priceCents};
    }
  }
  const shownIds = new Set(Object.values(purchasable).map((plan) => plan.id));
  const extraPlans: BoxPlan[] = result.ok
    ? sortBoxPlans(result.plans.filter((plan) => !shownIds.has(plan.id)))
    : [];
  return {
    purchasable,
    extraPlans,
    canonicalUrl: canonicalUrl(request, '/collections/all'),
  };
}

export default function Collection() {
  const {purchasable, extraPlans} = useLoaderData<typeof loader>();

  return (
    <article className="editorial-page boxes-page" aria-labelledby="boxes-title">
      <EditorialHero
        description="Chaque box contient le matériel, les outils et le guide pas à pas pour découvrir une nouvelle activité créative, à ton rythme."
        headingId="boxes-title"
        note="Envie d’une surprise chaque mois ? Découvre aussi nos abonnements."
        title="Nos box"
        tone="blush"
      />
      <section className="page-width collection boxes-page-grid">
        <div className="products-grid">
          {BOX_LIST.map((box) => (
            <article
              aria-labelledby={`box-${box.slug}-title`}
              className="product-item"
              key={box.slug}
            >
              <div className="product-item-media">
                {box.image ? (
                  <>
                    <img
                      alt={box.image.alt}
                      decoding="async"
                      loading="lazy"
                      src={box.image.src}
                    />
                    <GeneratedImageNote />
                  </>
                ) : (
                  <BoxIllustration craft={box.slug} />
                )}
              </div>
              <div className="product-item-content">
                <h3 id={`box-${box.slug}-title`}>{box.title}</h3>
                <p>{box.tagline}</p>
                {box.project || box.duration || box.level ? (
                  <dl className="box-details">
                    {box.project ? (
                      <>
                        <dt>Réalisation</dt>
                        <dd>{box.project}</dd>
                      </>
                    ) : null}
                    {box.duration ? (
                      <>
                        <dt>Durée</dt>
                        <dd>{box.duration}</dd>
                      </>
                    ) : null}
                    {box.level ? (
                      <>
                        <dt>Niveau</dt>
                        <dd>{box.level}</dd>
                      </>
                    ) : null}
                  </dl>
                ) : null}
                <ul className="subscription-feature-list">
                  {box.included.map((item) => (
                    <li key={item}>
                      <Check aria-hidden="true" />
                      {item}
                    </li>
                  ))}
                </ul>
                {purchasable[box.slug] ? (
                  <>
                    <p className="product-item-price">
                      {formatPrice(purchasable[box.slug].priceCents)}
                    </p>
                    <AddToCartButton
                      boxPlanId={purchasable[box.slug].id}
                      className="button button-primary product-item-cta"
                      onAdd={() =>
                        capture('cta_click', {
                          placement: 'boxes_card',
                          activity: box.activity,
                          checkout: true,
                        })
                      }
                    />
                  </>
                ) : (
                  <Link
                    className="button button-primary product-item-cta"
                    to={`/me-prevenir?activity=${box.activity}`}
                    onClick={() =>
                      capture('cta_click', {
                        placement: 'boxes_card',
                        activity: box.activity,
                      })
                    }
                >
                    Préviens-moi
                </Link>
                )}
              </div>
            </article>
          ))}
        </div>
      </section>
      {extraPlans.length > 0 ? (
        <section
          aria-labelledby="boxes-all-plans-title"
          className="page-width collection boxes-page-grid"
        >
          <div className="section-heading">
            <h2 id="boxes-all-plans-title">Toutes les box disponibles</h2>
            <p>Choisis ta thématique et ton niveau.</p>
          </div>
          <div className="products-grid">
            {extraPlans.map((plan) => (
              <article
                aria-labelledby={`plan-${plan.id}-title`}
                className="product-item"
                key={plan.id}
              >
                <div className="product-item-content">
                  <span className="product-badge">
                    {THEME_LABELS[plan.theme]} · Niveau {plan.level}
                  </span>
                  <h3 id={`plan-${plan.id}-title`}>{plan.name}</h3>
                  {plan.description ? <p>{plan.description}</p> : null}
                  <p className="product-item-price">
                    {formatPrice(plan.priceCents)}
                  </p>
                  <AddToCartButton
                    boxPlanId={plan.id}
                    className="button button-primary product-item-cta"
                    onAdd={() =>
                      capture('cta_click', {
                        placement: 'boxes_plan',
                        theme: plan.theme,
                        level: plan.level,
                        checkout: true,
                      })
                    }
                  />
                </div>
              </article>
            ))}
          </div>
        </section>
      ) : null}
      <FaqSection />
    </article>
  );
}
