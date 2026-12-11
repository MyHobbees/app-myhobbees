export function createContentSecurityPolicy() {
  const nonce = btoa(crypto.randomUUID());

  const header = [
    "default-src 'self'",
    `script-src 'self' 'nonce-${nonce}' https://eu-assets.i.posthog.com`,
    "style-src 'self' 'unsafe-inline' https://fonts.googleapis.com",
    "font-src 'self' https://fonts.gstatic.com",
    "img-src 'self' data:",
    "connect-src 'self' https://eu.i.posthog.com https://eu-assets.i.posthog.com",
  ].join('; ');

  return {nonce, header};
}
