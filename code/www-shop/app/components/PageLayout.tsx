import {Aside} from '~/components/Aside';
import {Footer} from '~/components/Footer';
import {Header, HeaderCtaLink, HeaderMenu} from '~/components/Header';

export function PageLayout({children = null}: {children?: React.ReactNode}) {
  return (
    <Aside.Provider>
      <MobileMenuAside />
      <Header />
      <main>{children}</main>
      <Footer />
    </Aside.Provider>
  );
}

function MobileMenuAside() {
  return (
    <Aside type="mobile" heading="MENU">
      <HeaderMenu viewport="mobile" />
      <div className="mobile-menu-actions">
        <HeaderCtaLink placement="mobile_menu" />
      </div>
    </Aside>
  );
}
