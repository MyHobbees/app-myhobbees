import {useEffect} from 'react';
import {
  data,
  Outlet,
  useRouteError,
  isRouteErrorResponse,
  type ShouldRevalidateFunction,
  Links,
  Meta,
  Scripts,
  ScrollRestoration,
  useRouteLoaderData,
} from 'react-router';
import type {Route} from './+types/root';
import favicon from '~/assets/app-logo-noel.webp';
import {attributionCookie, captureAttribution, readAttribution} from '~/lib/attribution';
import {cartCount} from '~/lib/cart';
import {readCart} from '~/lib/cart.server';
import {fetchCheckoutEnabled} from '~/lib/checkout';
import {apiBaseUrl, posthogConfig} from '~/lib/env';
import {useNonce} from '~/lib/nonce';
import {initPostHog} from '~/lib/posthog';
import {canonicalUrl, defaultShareTags, organizationJsonLd} from '~/lib/seo';
import resetStyles from '~/styles/reset.css?url';
import appStyles from '~/styles/app.css?url';
import {PageLayout} from './components/PageLayout';

const SITE_DESCRIPTION =
  'My Hobbees propose des box créatives surprise pour découvrir de nouvelles activités, apprendre à ton rythme et prendre du temps pour toi.';

export type RootLoader = typeof loader;

export const meta: Route.MetaFunction = ({data}) => [
  {title: 'My Hobbees - Découvre un nouveau hobby à ton rythme'},
  {
    name: 'description',
    content: SITE_DESCRIPTION,
  },
  ...(data?.siteOrigin ? defaultShareTags(data.siteOrigin) : []),
];

/**
 * This is important to avoid re-fetching root queries on sub-navigations
 */
export const shouldRevalidate: ShouldRevalidateFunction = ({
  formMethod,
  currentUrl,
  nextUrl,
}) => {
  // revalidate when a mutation is performed
  if (formMethod && formMethod !== 'GET') return true;

  // revalidate when manually revalidating via useRevalidator
  if (currentUrl.toString() === nextUrl.toString()) return true;

  // Defaulting to no revalidation for root loader data to improve performance.
  // When using this feature, you risk your UI getting out of sync with your server.
  // Use with caution. If you are uncomfortable with this optimization, update the
  // line below to `return defaultShouldRevalidate` instead.
  // For more details see: https://remix.run/docs/en/main/route/should-revalidate
  return false;
};

/**
 * The main and reset stylesheets are added in the Layout component
 * to prevent a bug in development HMR updates.
 *
 * This avoids the "failed to execute 'insertBefore' on 'Node'" error
 * that occurs after editing and navigating to another page.
 *
 * It's a temporary fix until the issue is resolved.
 * https://github.com/remix-run/remix/issues/9242
 */
export function links() {
  return [
    {
      rel: 'preconnect',
      href: 'https://fonts.googleapis.com',
    },
    {
      rel: 'preconnect',
      href: 'https://fonts.gstatic.com',
      crossOrigin: 'anonymous',
    },
    {
      rel: 'stylesheet',
      href: 'https://fonts.googleapis.com/css2?family=Fredoka:wght@500;600;700&family=Hind:wght@400;500;600;700&display=swap',
    },
    {rel: 'icon', type: 'image/webp', href: favicon},
  ];
}

export async function loader({request}: Route.LoaderArgs) {
  const existingAttribution = await readAttribution(request);
  const captured = existingAttribution
    ? null
    : captureAttribution(new URL(request.url), request.headers.get('Referer') ?? '');

  const organizationSchema = organizationJsonLd({
    description: SITE_DESCRIPTION,
    url: canonicalUrl(request, '/'),
  });

  const checkoutEnabled = await fetchCheckoutEnabled(apiBaseUrl());
  const clearsCart = new URL(request.url).pathname === '/commande-succes';

  const payload = {
    organizationSchema,
    siteOrigin: new URL(canonicalUrl(request, '/')).origin,
    posthog: posthogConfig(),
    checkoutEnabled,
    ...(checkoutEnabled
      ? {cartCount: clearsCart ? 0 : cartCount(await readCart(request))}
      : {}),
  };

  if (!captured) return payload;

  return data(payload, {
    headers: {'Set-Cookie': await attributionCookie.serialize(captured)},
  });
}

export function Layout({children}: {children?: React.ReactNode}) {
  const nonce = useNonce();
  const data = useRouteLoaderData<RootLoader>('root');

  return (
    <html lang="fr">
      <head>
        <meta charSet="utf-8" />
        <meta name="viewport" content="width=device-width,initial-scale=1" />
        <link rel="stylesheet" href={resetStyles}></link>
        <link rel="stylesheet" href={appStyles}></link>
        <Meta />
        <Links />
        {data?.organizationSchema ? (
          <script
            type="application/ld+json"
            dangerouslySetInnerHTML={{__html: data.organizationSchema}}
          />
        ) : null}
      </head>
      <body>
        {children}
        <ScrollRestoration nonce={nonce} />
        <Scripts nonce={nonce} />
      </body>
    </html>
  );
}

export default function App() {
  const data = useRouteLoaderData<RootLoader>('root');

  useEffect(() => {
    if (data?.posthog?.key) {
      initPostHog(data.posthog.key, data.posthog.host);
    }
  }, [data?.posthog?.key, data?.posthog?.host]);

  if (!data) {
    return <Outlet />;
  }

  return (
    <PageLayout>
      <Outlet />
    </PageLayout>
  );
}

export function ErrorBoundary() {
  const error = useRouteError();
  let errorMessage = 'Une erreur inconnue est survenue';
  let errorStatus = 500;

  if (isRouteErrorResponse(error)) {
    errorMessage = error?.data?.message ?? error.data;
    errorStatus = error.status;
  } else if (error instanceof Error) {
    errorMessage = error.message;
  }

  return (
    <div className="route-error">
      <h1>Oups</h1>
      <h2>{errorStatus}</h2>
      {errorMessage && (
        <fieldset>
          <pre>{errorMessage}</pre>
        </fieldset>
      )}
    </div>
  );
}
