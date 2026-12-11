import {Link, useLoaderData} from 'react-router';
import type {Route} from './+types/collections.all';
import {Check} from 'lucide-react';
import {CheckoutButton} from '~/components/CheckoutButton';
import {BoxIllustration} from '~/components/BoxIllustration';
import {EditorialHero} from '~/components/EditorialHero';
import {FaqSection} from '~/components/FaqSection';
import {GeneratedImageNote} from '~/components/GeneratedImageNote';
import {BOX_LIST} from '~/lib/boxes';
import {fetchCheckoutEnabled, FORMULES_CTA_LABEL, useCheckoutEnabled} from '~/lib/checkout';
import {apiBaseUrl} from '~/lib/env';
import {
  boxPlanForTheme,
  fetchPublicBoxPlans,
  formatPrice,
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
  return {
    purchasable,
    canonicalUrl: canonicalUrl(request, '/collections/all'),
  };
}

export default function Collection() {
  const {purchasable} = useLoaderData<typeof loader>();
  const checkoutEnabled = useCheckoutEnabled();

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
                    <CheckoutButton
                      checkout={{
                        type: 'one_off',
                        boxPlanId: purchasable[box.slug].id,
                      }}
                      className="button button-primary product-item-cta"
                      onClick={() =>
                        capture('cta_click', {
                          placement: 'boxes_card',
                          activity: box.activity,
                          checkout: true,
                        })
                      }
                    >
                      Acheter
                    </CheckoutButton>
                  </>
                ) : (
                  <Link
                    className="button button-primary product-item-cta"
                    to={
                      checkoutEnabled
                        ? '/formules'
                        : `/me-prevenir?activity=${box.activity}`
                    }
                    onClick={() =>
                      capture('cta_click', {
                        placement: 'boxes_card',
                        activity: box.activity,
                      })
                    }
                >
                    {checkoutEnabled ? FORMULES_CTA_LABEL : 'Préviens-moi'}
                </Link>
                )}
              </div>
            </article>
          ))}
        </div>
      </section>
      <FaqSection />
    </article>
  );
}
