import {createCookie} from 'react-router';
import {cartCookieSecret} from '~/lib/env';
import {parseCartLines, type CartLine} from '~/lib/cart';

const cartCookie = createCookie('mh_cart', {
  httpOnly: true,
  maxAge: 60 * 60 * 24 * 30,
  path: '/',
  sameSite: 'lax',
  secrets: [cartCookieSecret()],
  secure: process.env.NODE_ENV === 'production',
});

export async function readCart(request: Request): Promise<CartLine[]> {
  try {
    const value: unknown = await cartCookie.parse(request.headers.get('Cookie'));
    return parseCartLines(value);
  } catch {
    return [];
  }
}

export function serializeCart(lines: readonly CartLine[]): Promise<string> {
  return cartCookie.serialize(lines);
}

export function clearCartCookie(): Promise<string> {
  return cartCookie.serialize([], {maxAge: 0, expires: new Date(0)});
}
