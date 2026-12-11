import {Suspense} from 'react';
import {Await, NavLink} from 'react-router';
import {Mail} from 'lucide-react';
import type {FooterQuery, HeaderQuery} from 'storefrontapi.generated';
import {getMenuItemUrl} from '~/lib/menu';
import {shouldUseFallbackMenu} from '~/lib/storefront';

interface FooterProps {
  footer: Promise<FooterQuery | null>;
  header: HeaderQuery;
  publicStoreDomain: string;
}

type FooterMenuProps = {
  menu: FooterQuery['menu'] | null | undefined;
  primaryDomainUrl: FooterProps['header']['shop']['primaryDomain']['url'];
  publicStoreDomain: string;
};

export function Footer({
  footer: footerPromise,
  header,
  publicStoreDomain,
}: FooterProps) {
  return (
    <footer className="footer">
      <div className="footer-newsletter-band">
        <div className="footer-newsletter-inner">
          <ul className="footer-socials" aria-label="Réseaux sociaux">
            <li>
              <button
                type="button"
                className="footer-social-link"
                disabled
                aria-label="Instagram (bientôt disponible)"
              >
                <InstagramIcon />
              </button>
            </li>
          </ul>
        </div>
      </div>

      <div className="footer-main">
        <div className="footer-main-inner">
          <section
            className="footer-sitemap"
            aria-labelledby="footer-sitemap-title"
          >
            <h2 id="footer-sitemap-title">Plan du site</h2>
            <Suspense
              fallback={
                <FooterSiteMenu
                  menu={null}
                  primaryDomainUrl={header.shop.primaryDomain.url}
                  publicStoreDomain={publicStoreDomain}
                />
              }
            >
              <Await resolve={footerPromise}>
                {(footer) => (
                  <FooterSiteMenu
                    menu={footer?.menu}
                    primaryDomainUrl={header.shop.primaryDomain.url}
                    publicStoreDomain={publicStoreDomain}
                  />
                )}
              </Await>
            </Suspense>
          </section>

          <section
            className="footer-contact"
            aria-labelledby="footer-contact-title"
          >
            <h2 id="footer-contact-title">Nous contacter</h2>
            <p>
              Une question ? Envie de devenir partenaires ?
              <br />
              Envoie nous un mail :
            </p>
            <a
              className="footer-contact-email"
              href="mailto:myhobbees@gmail.com"
            >
              <Mail aria-hidden="true" />
              myhobbees@gmail.com
            </a>
          </section>
        </div>

        <Suspense
          fallback={
            <FooterLegalMenu
              menu={null}
              primaryDomainUrl={header.shop.primaryDomain.url}
              publicStoreDomain={publicStoreDomain}
            />
          }
        >
          <Await resolve={footerPromise}>
            {(footer) => (
              <FooterLegalMenu
                menu={footer?.menu}
                primaryDomainUrl={header.shop.primaryDomain.url}
                publicStoreDomain={publicStoreDomain}
              />
            )}
          </Await>
        </Suspense>

        <p className="footer-copyright">
          © {new Date().getFullYear()} My Hobbees. Tous droits réservés
        </p>
      </div>
    </footer>
  );
}

function FooterSiteMenu({primaryDomainUrl, publicStoreDomain}: FooterMenuProps) {
  // The sitemap mirrors the site-owned navigation (see SITE_MENU_ITEMS in
  // Header.tsx), not the Shopify admin menu.
  return (
    <nav className="footer-menu" aria-label="Plan du site">
      {FALLBACK_SITE_MENU.items.map((item) => (
        <FooterLink
          key={item.id}
          item={item}
          primaryDomainUrl={primaryDomainUrl}
          publicStoreDomain={publicStoreDomain}
        />
      ))}
    </nav>
  );
}

function FooterLegalMenu({menu, primaryDomainUrl, publicStoreDomain}: FooterMenuProps) {
  const useFallbackMenu = shouldUseFallbackMenu(
    publicStoreDomain,
    menu?.items.length ?? 0,
  );
  // Privacy Policy is excluded here: it's a distinct document from the
  // French "mentions légales" notice, which isn't a Shopify policy type and
  // is instead a static page at /policies (see policies._index.tsx).
  const items = useFallbackMenu
    ? FALLBACK_LEGAL_MENU.items
    : (menu?.items.filter(
        (item) => item.type === 'SHOP_POLICY' && item.title !== 'Privacy Policy',
      ) ?? FALLBACK_LEGAL_MENU.items);

  return (
    <nav className="footer-legal" aria-label="Informations légales">
      {items.map((item) => (
        <FooterLink
          key={item.id}
          item={item}
          primaryDomainUrl={primaryDomainUrl}
          publicStoreDomain={publicStoreDomain}
        />
      ))}
      <NavLink end prefetch="intent" to="/policies">
        Mentions légales
      </NavLink>
    </nav>
  );
}

function FooterLink({
  item,
  primaryDomainUrl,
  publicStoreDomain,
}: {
  item: {id: string; title: string; url?: string | null};
  primaryDomainUrl: FooterProps['header']['shop']['primaryDomain']['url'];
  publicStoreDomain: string;
}) {
  if (!item.url) return null;

  const url = getMenuItemUrl(item.url, primaryDomainUrl, publicStoreDomain);
  const isExternal = !url.startsWith('/');

  return isExternal ? (
    <a href={url} rel="noopener noreferrer" target="_blank">
      {getFooterItemTitle(item.title)}
    </a>
  ) : (
    <NavLink end prefetch="intent" to={url}>
      {getFooterItemTitle(item.title)}
    </NavLink>
  );
}

const FOOTER_TITLE_TRANSLATIONS: Record<string, string> = {
  'Privacy Policy': 'Politique de confidentialité',
  'Refund Policy': 'Politique de remboursement',
  'Shipping Policy': 'Politique de livraison',
  'Terms of Service': 'CGU',
};

function getFooterItemTitle(title: string) {
  return FOOTER_TITLE_TRANSLATIONS[title] ?? title;
}

const FALLBACK_SITE_MENU = {
  id: 'my-hobbees-fallback-footer-site',
  items: [
    {
      id: 'fallback-home',
      resourceId: null,
      tags: [],
      title: 'Accueil',
      type: 'HTTP',
      url: '/',
      items: [],
    },
    {
      id: 'fallback-subscriptions',
      resourceId: null,
      tags: [],
      title: 'Nos abonnements',
      type: 'HTTP',
      url: '/abonnements',
      items: [],
    },
    {
      id: 'fallback-boxes',
      resourceId: null,
      tags: [],
      title: 'Nos box',
      type: 'HTTP',
      url: '/collections/all',
      items: [],
    },
    {
      id: 'fallback-about',
      resourceId: null,
      tags: [],
      title: 'Qui sommes-nous',
      type: 'HTTP',
      url: '/qui-sommes-nous',
      items: [],
    },
  ],
};

const FALLBACK_LEGAL_MENU = {
  id: 'my-hobbees-fallback-footer-legal',
  items: [
    {
      id: 'fallback-terms',
      resourceId: null,
      tags: [],
      title: 'CGU',
      type: 'SHOP_POLICY',
      url: '/policies/terms-of-service',
      items: [],
    },
    {
      id: 'fallback-refund',
      resourceId: null,
      tags: [],
      title: 'Politique de remboursement',
      type: 'SHOP_POLICY',
      url: '/policies/refund-policy',
      items: [],
    },
    {
      id: 'fallback-shipping',
      resourceId: null,
      tags: [],
      title: 'Politique de livraison',
      type: 'SHOP_POLICY',
      url: '/policies/shipping-policy',
      items: [],
    },
  ],
};

/* Lucide doesn't ship brand marks, so this social glyph is
   hand-drawn to match the app's lucide stroke style (24px, round caps). */
function InstagramIcon() {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <rect x="3" y="3" width="18" height="18" rx="5" />
      <circle cx="12" cy="12" r="4.2" />
      <circle cx="17.2" cy="6.8" r="0.6" fill="currentColor" stroke="none" />
    </svg>
  );
}
