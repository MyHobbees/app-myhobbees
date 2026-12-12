import {createCookie} from 'react-router';
import {cartCookieSecret} from '~/lib/env';
import {EMPTY_CART, parseCart, type Cart} from '~/lib/cart';

const cartCookie = createCookie('mh_cart', {
  httpOnly: true,
  maxAge: 60 * 60 * 24 * 30,
  path: '/',
  sameSite: 'lax',
  secrets: [cartCookieSecret()],
  secure: process.env.NODE_ENV === 'production',
});

export async function readCart(request: Request): Promise<Cart> {
  try {
    const value: unknown = await cartCookie.parse(request.headers.get('Cookie'));
    return parseCart(value);
  } catch {
    return EMPTY_CART;
  }
}

export function serializeCart(cart: Cart): Promise<string> {
  return cartCookie.serialize({
    lines: cart.lines,
    subscription_plan_id: cart.subscriptionPlanId,
  });
}

export function clearCartCookie(): Promise<string> {
  return cartCookie.serialize(EMPTY_CART, {maxAge: 0, expires: new Date(0)});
}
