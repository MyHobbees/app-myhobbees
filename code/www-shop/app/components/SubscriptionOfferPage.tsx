import {Link} from 'react-router';
import {Money} from '@shopify/hydrogen';
import {CircleCheck, Check, Info, RefreshCw, Package} from 'lucide-react';
import type {LucideIcon} from 'lucide-react';
import type {MoneyV2} from '@shopify/hydrogen/storefront-api-types';
import appLogo from '~/assets/app-logo.webp';
import {AddToCartButton} from '~/components/AddToCartButton';
import {useAside} from '~/components/Aside';
import {BoxIllustration} from '~/components/BoxIllustration';
import {FaqSection} from '~/components/FaqSection';
import {GeneratedImageNote} from '~/components/GeneratedImageNote';
import {HowItWorks} from '~/components/HowItWorks';
import {BOX_LIST} from '~/lib/boxes';
import {FREE_SIGNUP_NOTE, NOTIFY_CTA_LABEL} from '~/lib/ctaLabel';
import {capture} from '~/lib/posthog';
import type {SubscriptionOffer} from '~/lib/subscriptionOffers';
import {getSubscriptionCtaLabel} from '~/lib/subscriptions';

const PROMISES: readonly {
  description: string;
  icon: LucideIcon;
  title: string;
}[] = [
  {
    description: 'Le matériel et le guide sont réunis dans ta box.',
    icon: Package,
    title: 'Tout est inclus',
  },
  {
    description: 'Chaque activité est pensée pour se lancer sereinement.',
    icon: CircleCheck,
    title: 'Accessible aux débutants',
  },
  {
    description: 'Un nouvel univers créatif pour nourrir ta curiosité.',
    icon: RefreshCw,
    title: 'Une surprise chaque mois',
  },
];

export interface SubscriptionOfferPurchase {
  available: boolean;
  merchandiseId: string;
  price: Pick<MoneyV2, 'amount' | 'currencyCode'>;
  sellingPlanId: string | null;
}

/**
 * Shared presentation for a subscription formula. Both /abonnements/box-creative
 * and /abonnements/box-app render this with their own `SubscriptionOffer` data —
 * see app/lib/subscriptionOffers.ts. When a real Shopify product/selling plan is
 * wired to the offer (`offer.future`), the route loader passes `purchase` and the
 * price + CTAs switch from the "notify me" links to a real add-to-cart flow.
 */
export function SubscriptionOfferPage({
  offer,
  purchase = null,
}: {
  offer: SubscriptionOffer;
  purchase?: SubscriptionOfferPurchase | null;
}) {
  return (
    <article
      className="editorial-page subscription-offer-page"
      aria-labelledby="offer-title"
    >
      <section className="offer-hero">
        <div className="offer-hero-media-column">
          {offer.media ? (
            <div className="offer-hero-media">
              <img
                alt={offer.media.alt}
                decoding="async"
                loading="eager"
                src={offer.media.src}
              />
            </div>
          ) : (
            <div className="offer-hero-media offer-hero-media--logo">
              <img
                alt="Logo de l’application My Hobbees"
                className="offer-hero-logo"
                decoding="async"
                loading="eager"
                src={appLogo}
              />
            </div>
          )}
          {offer.media ? (
            <GeneratedImageNote caption={offer.media.caption} />
          ) : null}
        </div>
        <div className="offer-hero-copy">
          <div className="offer-hero-tags">
            <span className="offer-tag">{offer.badge}</span>
            {offer.label ? (
              <span className="offer-tag-featured">{offer.label}</span>
            ) : null}
          </div>
          <h1 id="offer-title">{offer.title}</h1>
          <p className="offer-hero-description">{offer.tagline}</p>

          <div className="offer-price-card">
            <p className="offer-price-line">
              {purchase ? (
                <>
                  <Money
                    as="span"
                    className="offer-price-amount"
                    data={purchase.price}
                  />
                  <span className="offer-price-interval">/ mois</span>
                </>
              ) : offer.price ? (
                <>
                  <span className="offer-price-amount">
                    {offer.price.amount} {offer.price.currencyCode}
                  </span>
                  <span className="offer-price-interval">
                    {offer.price.intervalLabel}
                  </span>
                </>
              ) : (
                <>
                  <span className="offer-price-amount">
                    {offer.estimatedPrice.amount}
                  </span>
                  <span className="offer-price-interval">/ mois</span>
                  <span className="offer-price-pill">tarif prévisionnel</span>
                </>
              )}
            </p>
            <hr className="offer-price-divider" />
            <p className="offer-price-cadence">
              <Check aria-hidden="true" />
              {offer.cadence}
            </p>
          </div>

          <div className="offer-hero-actions">
            <OfferCta offer={offer} purchase={purchase} />
            <p className="offer-note">
              {purchase
                ? 'Paiement sécurisé via le checkout Shopify. Une box créative livrée chaque mois.'
                : FREE_SIGNUP_NOTE}
            </p>
          </div>
        </div>
      </section>

      <HowItWorks headingId="offer-how-title" />

      <section className="offer-section" aria-labelledby="offer-included-title">
        <h2 className="offer-section-title" id="offer-included-title">
          Ce qui est inclus
        </h2>
        {offer.includedMedia ? (
          <div className="offer-included-split">
            <ul className="offer-included-cards">
              {offer.included.map(({icon: Icon, label}) => (
                <li className="offer-included-card" key={label}>
                  <span className="offer-icon-circle">
                    <Icon aria-hidden="true" />
                  </span>
                  <span className="offer-included-card-label">{label}</span>
                </li>
              ))}
            </ul>
            <figure className="offer-included-figure">
              <div className="offer-included-photo">
                <img
                  alt={offer.includedMedia.alt}
                  decoding="async"
                  loading="lazy"
                  src={offer.includedMedia.src}
                />
              </div>
              <GeneratedImageNote />
            </figure>
          </div>
        ) : (
          <ul className="offer-included-rows">
            {offer.included.map(({icon: Icon, label}) => (
              <li className="offer-included-row" key={label}>
                <span className="offer-icon-circle">
                  <Icon aria-hidden="true" />
                </span>
                <span className="offer-included-row-label">{label}</span>
              </li>
            ))}
          </ul>
        )}
      </section>

      {offer.showsExamples ? (
        <section
          className="offer-section"
          aria-labelledby="offer-examples-title"
        >
          <div className="offer-examples-heading">
            <h2 className="offer-section-title" id="offer-examples-title">
              Exemples de box
            </h2>
            <p>Chaque mois, une activité différente.</p>
          </div>
          <div className="offer-examples-grid">
            {BOX_LIST.map((box) => (
              <article className="offer-example-card" key={box.slug}>
                <div className="offer-example-media">
                  <BoxIllustration craft={box.slug} />
                </div>
                <div className="offer-example-content">
                  <h3>{box.title}</h3>
                  <ul>
                    {box.included.map((item) => (
                      <li key={item}>
                        <Check aria-hidden="true" />
                        {item}
                      </li>
                    ))}
                  </ul>
                </div>
              </article>
            ))}
          </div>
        </section>
      ) : null}

      {offer.appExperience ? (
        <section className="offer-section" aria-labelledby="offer-app-title">
          <img
            alt="Logo de l’application My Hobbees"
            className="offer-app-logo"
            decoding="async"
            loading="lazy"
            src={appLogo}
          />
          <h2
            className="offer-section-title offer-section-title--centered"
            id="offer-app-title"
          >
            {offer.appExperience.title}
          </h2>
          <ul className="offer-app-grid">
            {offer.appExperience.features.map(
              ({description, icon: Icon, title}) => (
                <li className="offer-app-card" key={title}>
                  <Icon aria-hidden="true" />
                  <h3>{title}</h3>
                  <p>{description}</p>
                </li>
              ),
            )}
          </ul>
          <p className="offer-app-notice">
            <Info aria-hidden="true" />
            {offer.appExperience.disclaimer}
          </p>
        </section>
      ) : null}

      <section className="offer-section offer-section--promise">
        <div className="offer-promise">
          <div className="offer-promise-copy">
            <h2>{offer.editorial?.title ?? 'Pourquoi My Hobbees ?'}</h2>
            {offer.editorial ? <p>{offer.editorial.description}</p> : null}
          </div>
          <ul className="offer-promise-items">
            {PROMISES.map(({description, icon: Icon, title}) => (
              <li className="offer-promise-item" key={title}>
                <span className="offer-icon-circle offer-icon-circle--small">
                  <Icon aria-hidden="true" />
                </span>
                <div>
                  <h3>{title}</h3>
                  <p>{description}</p>
                </div>
              </li>
            ))}
          </ul>
        </div>
      </section>

      <section
        className="offer-section offer-section--next"
        aria-labelledby="offer-final-cta-title"
      >
        <div className="offer-next">
          <h2 id="offer-final-cta-title">Prochaine étape</h2>
          <p>
            {purchase
              ? 'Choisis ta formule et reçois ta première box créative surprise chez toi.'
              : 'Sois informé·e dès l’ouverture de cette formule.'}
          </p>
          <div className="offer-next-actions">
            <OfferCta offer={offer} purchase={purchase} />
            <Link className="offer-compare-link" to="/abonnements">
              Comparer les formules
            </Link>
          </div>
          {purchase ? null : <p className="offer-note">{FREE_SIGNUP_NOTE}</p>}
        </div>
      </section>

      <FaqSection />
    </article>
  );
}

function OfferCta({
  offer,
  purchase,
}: {
  offer: SubscriptionOffer;
  purchase: SubscriptionOfferPurchase | null;
}) {
  const {open} = useAside();

  if (!purchase) {
    return (
      <Link
        className="button button-primary offer-cta"
        to={`/me-prevenir?offer=${offer.slug}`}
        onClick={() =>
          capture('offer_click', {
            offer: offer.slug,
            price: offer.price?.amount ?? null,
          })
        }
      >
        {NOTIFY_CTA_LABEL}
      </Link>
    );
  }

  return (
    <AddToCartButton
      className="button button-primary offer-cta"
      disabled={!purchase.available}
      lines={[
        {
          merchandiseId: purchase.merchandiseId,
          quantity: 1,
          sellingPlanId: purchase.sellingPlanId ?? undefined,
        },
      ]}
      onClick={() => {
        open('cart');
      }}
    >
      {purchase.available
        ? getSubscriptionCtaLabel(offer.future.subscriptionKind)
        : 'Épuisé'}
    </AddToCartButton>
  );
}
