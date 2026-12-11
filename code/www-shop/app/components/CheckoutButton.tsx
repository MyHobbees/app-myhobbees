import {Form} from 'react-router';
import type {ReactNode} from 'react';
import type {CheckoutRequest} from '~/lib/checkout';

export function CheckoutButton({
  checkout,
  children,
  className,
  onClick,
}: {
  checkout: CheckoutRequest;
  children: ReactNode;
  className?: string;
  onClick?: () => void;
}) {
  return (
    <Form action="/checkout" method="post" className="checkout-form">
      <input name="type" type="hidden" value={checkout.type} />
      {checkout.type === 'one_off' ? (
        <input name="box_plan_id" type="hidden" value={checkout.boxPlanId} />
      ) : checkout.theme ? (
        <input name="theme" type="hidden" value={checkout.theme} />
      ) : null}
      <button className={className} onClick={onClick} type="submit">
        {children}
      </button>
    </Form>
  );
}
