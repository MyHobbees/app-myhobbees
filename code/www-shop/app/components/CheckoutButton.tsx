import {Form} from 'react-router';
import type {ReactNode} from 'react';

export function CheckoutButton({
  children,
  className,
  onClick,
  subscriptionPlanId,
}: {
  children: ReactNode;
  className?: string;
  onClick?: () => void;
  subscriptionPlanId: number;
}) {
  return (
    <Form action="/checkout" method="post" className="checkout-form">
      <input name="type" type="hidden" value="subscription" />
      <input
        name="subscription_plan_id"
        type="hidden"
        value={subscriptionPlanId}
      />
      <button className={className} onClick={onClick} type="submit">
        {children}
      </button>
    </Form>
  );
}
