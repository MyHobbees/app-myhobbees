import type {Route} from './+types/[sitemap.xml]';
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
  const urls = PUBLIC_PATHS.map(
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
