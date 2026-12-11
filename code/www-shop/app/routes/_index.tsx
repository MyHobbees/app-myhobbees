import {Link} from 'react-router';
import type {Route} from './+types/_index';
import {Reassurance} from '~/components/Reassurance';
import {FaqSection} from '~/components/FaqSection';
import {BoxIllustration} from '~/components/BoxIllustration';
import {GeneratedImageNote} from '~/components/GeneratedImageNote';
import {HowItWorks} from '~/components/HowItWorks';
import {BOX_LIST} from '~/lib/boxes';
import {FORMULES_CTA_LABEL, useCheckoutEnabled} from '~/lib/checkout';
import {NOTIFY_CTA_LABEL} from '~/lib/ctaLabel';
import {capture} from '~/lib/posthog';
import {buildOpenGraphTags, canonicalUrl} from '~/lib/seo';
import {SUBSCRIPTION_OFFERS} from '~/lib/subscriptionOffers';
import boxSurprise from '~/assets/box-surprise.webp';

const TITLE = 'Box créative surprise, loisirs créatifs | My Hobbees';
const DESCRIPTION =
  'My Hobbees propose des box créatives surprise pour découvrir de nouvelles activités, apprendre à ton rythme et prendre du temps pour toi.';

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
    canonicalUrl: canonicalUrl(request, '/'),
  };
}

export default function Homepage() {
  return (
    <div className="home">
      <Hero />
      <DreamSection />
      <ActivitiesSection />
      <MissionSection />
      <Reassurance />
      <FaqSection />
    </div>
  );
}

function Hero() {
  const checkoutEnabled = useCheckoutEnabled();
  return (
    <section className="home-hero" aria-labelledby="hero-title">
      <div className="page-width hero-grid">
        <div className="hero-content">
          <p className="eyebrow">Ta parenthèse créative, livrée chez toi</p>
          <h1 id="hero-title">Découvre un nouveau hobby à ton rythme</h1>
          <p className="hero-description">
            Des box créatives clés en main pour t’inspirer, apprendre et
            prendre du temps pour toi.
          </p>
          <div className="hero-actions">
            <Link
              className="button button-primary"
              to={checkoutEnabled ? '/formules' : '/me-prevenir'}
              onClick={() => capture('cta_click', {placement: 'home_hero'})}
            >
              {checkoutEnabled ? FORMULES_CTA_LABEL : NOTIFY_CTA_LABEL}
            </Link>
          </div>
        </div>
        <div className="hero-visual">
          <img
            alt="Box My Hobbees verte ouverte, remplie de papier de soie jaune"
            decoding="async"
            height="1000"
            loading="eager"
            src={boxSurprise}
            width="1000"
          />
          <GeneratedImageNote />
        </div>
      </div>
    </section>
  );
}

function DreamSection() {
  const checkoutEnabled = useCheckoutEnabled();
  return (
    <HowItWorks headingId="dream-title">
      <div className="dream-cta">
        <Link
          className="button button-primary"
          to={checkoutEnabled ? '/formules' : '/abonnements'}
        >
          {checkoutEnabled ? FORMULES_CTA_LABEL : 'Découvrir nos abonnements'}
        </Link>
      </div>
    </HowItWorks>
  );
}

function MissionSection() {
  const checkoutEnabled = useCheckoutEnabled();
  return (
    <section className="mission-section" aria-labelledby="mission-title">
      <div className="page-width section-heading centered">
        <h2 id="mission-title">Notre mission : t’aider à trouver ta passion</h2>
        <p>
          Nous croyons que la créativité se découvre en essayant, pas en
          cherchant le matériel parfait. My Hobbees prépare tout pour que tu
          puisses simplement commencer.
        </p>
        <Link
          className="button button-primary"
          to={checkoutEnabled ? '/formules' : '/abonnements'}
        >
          {checkoutEnabled ? FORMULES_CTA_LABEL : 'Découvrir nos abonnements'}
        </Link>
      </div>
    </section>
  );
}

function ActivitiesSection() {
  const checkoutEnabled = useCheckoutEnabled();
  return (
    <section className="home-activities" aria-labelledby="activities-title">
      <div className="page-width">
        <div className="section-heading centered">
          <h2 id="activities-title">Choisis ton activité</h2>
        </div>
        <ul className="home-activities-grid">
          {BOX_LIST.map(({slug, activity}) => (
            <li key={activity}>
              <Link
                className="home-activity-card"
                to={
                  checkoutEnabled
                    ? '/formules'
                    : `/me-prevenir?activity=${activity}`
                }
                onClick={() =>
                  capture('cta_click', {placement: 'home_activity', activity})
                }
              >
                <span className="home-activity-media">
                  <BoxIllustration craft={slug} />
                </span>
                <span className="home-activity-title">{activity}</span>
              </Link>
            </li>
          ))}
        </ul>
        <ul className="home-offers">
          {Object.values(SUBSCRIPTION_OFFERS).map((offer) => (
            <li key={offer.slug}>
              <Link
                className="home-offer-link"
                to={
                  checkoutEnabled
                    ? '/formules'
                    : `/me-prevenir?offer=${offer.slug}`
                }
                onClick={() =>
                  capture('cta_click', {
                    placement: 'home_offer',
                    offer: offer.slug,
                  })
                }
              >
                <span className="home-offer-title">{offer.title}</span>
                <span className="home-offer-price">
                  {offer.estimatedPrice.amount}{' '}
                  {offer.estimatedPrice.intervalLabel}
                </span>
              </Link>
            </li>
          ))}
        </ul>
      </div>
    </section>
  );
}
