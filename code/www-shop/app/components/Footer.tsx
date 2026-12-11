import {NavLink} from 'react-router';
import {Mail} from 'lucide-react';
import {FORMULES_CTA_LABEL, useCheckoutEnabled} from '~/lib/checkout';

const SITE_MENU = [
  {title: 'Accueil', to: '/'},
  {title: 'Nos abonnements', to: '/abonnements'},
  {title: 'Nos box', to: '/collections/all'},
  {title: 'Qui sommes-nous', to: '/qui-sommes-nous'},
] as const;

const LEGAL_MENU = [
  {title: 'CGU', to: '/policies/terms-of-service'},
  {title: 'Politique de remboursement', to: '/policies/refund-policy'},
  {title: 'Politique de livraison', to: '/policies/shipping-policy'},
  {title: 'Mentions légales', to: '/policies'},
] as const;

export function Footer() {
  const checkoutEnabled = useCheckoutEnabled();
  const siteMenu = checkoutEnabled
    ? [{title: FORMULES_CTA_LABEL, to: '/formules'}, ...SITE_MENU]
    : SITE_MENU;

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
            <nav className="footer-menu" aria-label="Plan du site">
              {siteMenu.map((item) => (
                <NavLink end key={item.to} prefetch="intent" to={item.to}>
                  {item.title}
                </NavLink>
              ))}
            </nav>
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

        <nav className="footer-legal" aria-label="Informations légales">
          {LEGAL_MENU.map((item) => (
            <NavLink end key={item.to} prefetch="intent" to={item.to}>
              {item.title}
            </NavLink>
          ))}
        </nav>

        <p className="footer-copyright">
          © {new Date().getFullYear()} My Hobbees. Tous droits réservés
        </p>
      </div>
    </footer>
  );
}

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
