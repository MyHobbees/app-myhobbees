import {Link, useFetcher} from 'react-router';
import type {ReactNode} from 'react';

export function AddSubscriptionButton({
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
  const fetcher = useFetcher<{ok: boolean; status?: string}>();
  const busy = fetcher.state !== 'idle';
  const result = fetcher.data;

  return (
    <fetcher.Form action="/panier" className="checkout-form" method="post">
      <input name="intent" type="hidden" value="add_subscription" />
      <input
        name="subscription_plan_id"
        type="hidden"
        value={subscriptionPlanId}
      />
      <button className={className} disabled={busy} onClick={onClick} type="submit">
        {children}
      </button>
      <p aria-live="polite" className="basket-feedback" role="status">
        {busy ? null : result?.ok ? (
          <>
            {result.status === 'replaced'
              ? 'Cet abonnement remplace celui qui était dans ton panier. '
              : result.status === 'unchanged'
                ? 'Cet abonnement est déjà dans ton panier. '
                : 'Ajouté au panier. '}
            <Link to="/panier">Voir le panier</Link>
          </>
        ) : result ? (
          'Impossible d’ajouter cet abonnement pour le moment.'
        ) : null}
      </p>
    </fetcher.Form>
  );
}
