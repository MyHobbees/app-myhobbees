export function apiBaseUrl(): string {
  return process.env.API_BASE_URL ?? '';
}

export function posthogConfig() {
  return {
    key: process.env.PUBLIC_POSTHOG_KEY ?? '',
    host: process.env.PUBLIC_POSTHOG_HOST ?? '',
  };
}

export function cartCookieSecret(): string {
  return process.env.CART_COOKIE_SECRET || 'my-hobbees-cart-dev-secret';
}
