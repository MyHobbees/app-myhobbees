import type {Route} from './+types/[sitemap.xml]';
import {fetchCheckoutEnabled} from '~/lib/checkout';
import {apiBaseUrl} from '~/lib/env';
import {canonicalUrl} from '~/lib/seo';

const PUBLIC_PATHS = [
  '/',
  '/collections/all',
  '/abonnements',
  '/abonnements/box-creative',
  '/abonnements/box-app',
  '/abonnements/app-only',
  '/qui-sommes-nous',
  '/me-prevenir',
] as const;

export async function loader({request}: Route.LoaderArgs) {
  const paths = (await fetchCheckoutEnabled(apiBaseUrl()))
    ? [...PUBLIC_PATHS, '/formules']
    : PUBLIC_PATHS;
  const urls = paths.map(
    (path) => `  <url><loc>${canonicalUrl(request, path)}</loc></url>`,
  ).join('\n');

  const body = `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
${urls}
</urlset>`;

  return new Response(body, {
    status: 200,
    headers: {
      'Content-Type': 'application/xml',
      'Cache-Control': `max-age=${60 * 60 * 24}`,
    },
  });
}
