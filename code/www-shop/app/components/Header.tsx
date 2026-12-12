import {Link, NavLink} from 'react-router';
import {Menu, ShoppingCart} from 'lucide-react';
import {useAside} from '~/components/Aside';
import {BOXES_CTA_LABEL, useCartCount, useCheckoutEnabled} from '~/lib/checkout';
import {NOTIFY_CTA_LABEL} from '~/lib/ctaLabel';
import {capture} from '~/lib/posthog';
import appLogo from '~/assets/app-logo-noel.webp';

type Viewport = 'desktop' | 'mobile';

const SITE_MENU_ITEMS = [
  {title: 'Accueil', to: '/', end: true},
  {title: 'Nos box', to: '/collections/all', end: false},
  {title: 'Nos abonnements', to: '/abonnements', end: false},
  {title: 'Qui sommes-nous', to: '/qui-sommes-nous', end: false},
] as const;

export function Header() {
  return (
    <>
      <header className="header">
        <NavLink
          aria-label="My Hobbees, accueil"
          className="brand"
          prefetch="intent"
          to="/"
          end
        >
          <img
            alt=""
            className="brand-logo"
            height="42"
            src={appLogo}
            width="42"
          />
          <strong>My Hobbees</strong>
        </NavLink>
        <HeaderMenu viewport="desktop" />
        <HeaderCtas />
      </header>
    </>
  );
}

export function HeaderMenu({viewport}: {viewport: Viewport}) {
  const className = `header-menu header-menu-${viewport}`;
  const {close} = useAside();
  const checkoutEnabled = useCheckoutEnabled();
  const cartCount = useCartCount();

  const itemClassName = ({
    isActive,
    isPending,
  }: {
    isActive: boolean;
    isPending: boolean;
  }) =>
    [
      'header-menu-item',
      isActive ? 'is-active' : '',
      isPending ? 'is-pending' : '',
    ]
      .filter(Boolean)
      .join(' ');

  return (
    <nav className={className} aria-label="Navigation principale">
      {SITE_MENU_ITEMS.map((item) => (
        <NavLink
          className={itemClassName}
          end={item.end}
          key={item.to}
          onClick={close}
          prefetch="intent"
          to={item.to}
        >
          {item.title}
        </NavLink>
      ))}
      {checkoutEnabled && viewport === 'mobile' ? (
        <NavLink className={itemClassName} onClick={close} to="/panier">
          {cartCount > 0 ? `Panier (${cartCount})` : 'Panier'}
        </NavLink>
      ) : null}
    </nav>
  );
}

function HeaderCtas() {
  return (
    <nav className="header-ctas" aria-label="Actions rapides">
      <HeaderCartLink />
      <span className="header-cta-desktop">
        <HeaderCtaLink placement="header" />
      </span>
      <HeaderMenuMobileToggle />
    </nav>
  );
}

export function HeaderCtaLink({placement}: {placement: string}) {
  const checkoutEnabled = useCheckoutEnabled();
  return (
    <Link
      className="header-action button button-primary"
      prefetch="intent"
      to={checkoutEnabled ? '/collections/all' : '/me-prevenir'}
      onClick={() => capture('cta_click', {placement})}
    >
      {checkoutEnabled ? BOXES_CTA_LABEL : NOTIFY_CTA_LABEL}
    </Link>
  );
}

function HeaderCartLink() {
  const checkoutEnabled = useCheckoutEnabled();
  const cartCount = useCartCount();
  if (!checkoutEnabled) return null;
  return (
    <Link
      aria-label={
        cartCount > 0 ? `Panier, ${cartCount} article(s)` : 'Panier'
      }
      className="header-action header-cart"
      to="/panier"
    >
      <ShoppingCart aria-hidden="true" />
      {cartCount > 0 ? (
        <span className="header-cart-count">{cartCount}</span>
      ) : null}
    </Link>
  );
}

function HeaderMenuMobileToggle() {
  const {open} = useAside();
  return (
    <button
      aria-label="Ouvrir le menu"
      className="header-action header-menu-mobile-toggle reset"
      onClick={() => open('mobile')}
      type="button"
    >
      <Menu aria-hidden="true" />
    </button>
  );
}
