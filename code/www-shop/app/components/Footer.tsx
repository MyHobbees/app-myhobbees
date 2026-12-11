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
      <div className="footer-socials-band">
        <div className="footer-socials-inner">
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
            <li>
              <a
                aria-label="TikTok"
                className="footer-social-link"
                href="https://www.tiktok.com/@myhobbees"
                rel="noopener noreferrer"
                target="_blank"
              >
                <TikTokIcon />
              </a>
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

  if (url.startsWith('/pages/contact')) {
    return <span aria-disabled="true">{getFooterItemTitle(item.title)}</span>;
  }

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
function TikTokIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24" fill="currentColor">
      <path d="M12.525.02c1.31-.02 2.61-.01 3.91-.02.08 1.53.63 3.09 1.75 4.17 1.12 1.11 2.7 1.62 4.24 1.79v4.03c-1.44-.05-2.89-.35-4.2-.97-.57-.26-1.1-.59-1.62-.93-.01 2.92.01 5.84-.02 8.75-.08 1.4-.54 2.79-1.35 3.94-1.31 1.92-3.58 3.17-5.91 3.21-1.43.08-2.86-.31-4.08-1.03-2.02-1.19-3.44-3.37-3.65-5.71-.02-.5-.03-1-.01-1.49.18-1.9 1.12-3.72 2.58-4.96 1.66-1.44 3.98-2.13 6.15-1.72.02 1.48-.04 2.96-.04 4.44-.99-.32-2.15-.23-3.02.37-.63.41-1.11 1.04-1.36 1.75-.21.51-.15 1.07-.14 1.61.24 1.64 1.82 3.02 3.5 2.87 1.12-.01 2.19-.66 2.77-1.61.19-.33.4-.67.41-1.06.1-1.79.06-3.57.07-5.36.01-4.03-.01-8.05.02-12.07z" />
    </svg>
  );
}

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
