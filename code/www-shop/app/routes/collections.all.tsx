import {Link} from 'react-router';
import type {Route} from './+types/collections.all';
import {Check} from 'lucide-react';
import {BoxIllustration} from '~/components/BoxIllustration';
import {EditorialHero} from '~/components/EditorialHero';
import {FaqSection} from '~/components/FaqSection';
import {BOXES, type BoxSlug} from '~/lib/boxes';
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
  return {
    canonicalUrl: canonicalUrl(request, '/collections/all'),
  };
}

const ACTIVITY_BY_SLUG: Record<BoxSlug, string> = {
  crochet: 'Crochet',
  couture: 'Couture',
  peinture: 'Peinture',
};

const BOXES_ORDER = [BOXES.crochet, BOXES.couture, BOXES.peinture];

export default function Collection() {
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
          {BOXES_ORDER.map((box) => (
            <article
              aria-labelledby={`box-${box.slug}-title`}
              className="product-item"
              key={box.slug}
            >
              <div className="product-item-media">
                {box.image ? (
                  <img
                    alt={box.image.alt}
                    decoding="async"
                    loading="lazy"
                    src={box.image.src}
                  />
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
                <Link
                  className="button button-primary product-item-cta"
                  to={`/me-prevenir?activity=${ACTIVITY_BY_SLUG[box.slug]}`}
                  onClick={() =>
                    capture('cta_click', {
                      placement: 'boxes_card',
                      activity: ACTIVITY_BY_SLUG[box.slug],
                    })
                  }
                >
                  Préviens-moi
                </Link>
              </div>
            </article>
          ))}
        </div>
      </section>
      <FaqSection />
    </article>
  );
}
