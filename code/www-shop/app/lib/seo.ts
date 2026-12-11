/**
 * Shared, framework-agnostic SEO building blocks: absolute canonical URLs,
 * Open Graph/Twitter meta entries, and a schema.org Organization/WebSite
 * JSON-LD serializer. Plain functions so both `root.tsx`'s loader and any
 * route's loader/meta function can use them without a React dependency.
 */

export function canonicalUrl(request: Request, path?: string): string {
  const url = new URL(request.url);
  const pathname = path ?? url.pathname;
  const normalizedPath = pathname.startsWith('/') ? pathname : `/${pathname}`;
  const origin = process.env.PUBLIC_SITE_URL
    ? new URL(process.env.PUBLIC_SITE_URL).origin
    : url.origin;
  return `${origin}${normalizedPath}`;
}

export interface OpenGraphTagsOptions {
  title: string;
  description?: string;
  url: string;
  image?: string;
  type?: 'website' | 'product' | 'article';
}

export type MetaTagEntry =
  | {property: string; content: string}
  | {name: string; content: string};

export const BRAND_NAME = 'My Hobbees';
const DEFAULT_SHARE_IMAGE_PATH = '/partage-myhobbees.jpg';

export function defaultShareTags(origin: string): MetaTagEntry[] {
  const image = `${origin}${DEFAULT_SHARE_IMAGE_PATH}`;
  return [
    {property: 'og:site_name', content: BRAND_NAME},
    {property: 'og:image', content: image},
    {name: 'twitter:image', content: image},
  ];
}

export function rootShareTags(
  matches: readonly ({id: string; data?: unknown} | undefined)[],
): MetaTagEntry[] {
  const root = matches.find((match) => match?.id === 'root')?.data as
    | {siteOrigin?: string}
    | undefined;
  return root?.siteOrigin ? defaultShareTags(root.siteOrigin) : [];
}

export function buildOpenGraphTags(
  opts: OpenGraphTagsOptions,
): MetaTagEntry[] {
  const image =
    opts.image ?? `${new URL(opts.url).origin}${DEFAULT_SHARE_IMAGE_PATH}`;
  const tags: MetaTagEntry[] = [
    {property: 'og:site_name', content: BRAND_NAME},
    {property: 'og:title', content: opts.title},
    ...(opts.description
      ? [{property: 'og:description', content: opts.description}]
      : []),
    {property: 'og:url', content: opts.url},
    {property: 'og:type', content: opts.type ?? 'website'},
    {name: 'twitter:card', content: 'summary_large_image'},
    {name: 'twitter:title', content: opts.title},
    ...(opts.description
      ? [{name: 'twitter:description', content: opts.description}]
      : []),
    {property: 'og:image', content: image},
    {name: 'twitter:image', content: image},
  ];

  return tags;
}

export interface OrganizationJsonLdShop {
  description?: string | null;
  url: string;
  logo?: string | null;
}

export function organizationJsonLd(shop: OrganizationJsonLdShop): string {
  const organization: Record<string, unknown> = {
    '@type': 'Organization',
    name: BRAND_NAME,
    url: shop.url,
  };
  if (shop.description) organization.description = shop.description;
  if (shop.logo) organization.logo = shop.logo;

  const website: Record<string, unknown> = {
    '@type': 'WebSite',
    name: BRAND_NAME,
    url: shop.url,
  };

  return escapeJsonLdForHtml(
    JSON.stringify({
      '@context': 'https://schema.org',
      '@graph': [organization, website],
    }),
  );
}

/**
 * Escapes a JSON-LD string for safe inlining into a raw `<script>` tag via
 * `dangerouslySetInnerHTML`, where React does not sanitize the content.
 * Guards against premature `</script>` termination and HTML-sensitive
 * characters, plus the U+2028/U+2029 line/paragraph separators that are
 * valid in JSON but illegal inside a JS string literal in some parsers.
 */
function escapeJsonLdForHtml(json: string): string {
  return json
    .replace(/&/g, '\\u0026')
    .replace(/</g, '\\u003c')
    .replace(/>/g, '\\u003e')
    .replace(/\u2028/g, '\\u2028')
    .replace(/\u2029/g, '\\u2029');
}
