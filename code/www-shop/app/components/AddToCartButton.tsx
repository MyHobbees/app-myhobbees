import {useFetcher} from 'react-router';

export function AddToCartButton({
  boxPlanId,
  className,
  onAdd,
}: {
  boxPlanId: number;
  className?: string;
  onAdd?: () => void;
}) {
  const fetcher = useFetcher<{ok: boolean; status?: string}>();
  const busy = fetcher.state !== 'idle';
  const result = fetcher.data;

  return (
    <fetcher.Form action="/panier" className="checkout-form" method="post">
      <input name="intent" type="hidden" value="add" />
      <input name="box_plan_id" type="hidden" value={boxPlanId} />
      <button
        className={className}
        disabled={busy}
        onClick={onAdd}
        type="submit"
      >
        Ajouter au panier
      </button>
      <p aria-live="polite" className="basket-feedback" role="status">
        {busy
          ? ''
          : result?.status === 'added'
            ? 'Ajouté au panier.'
            : result?.status === 'max'
              ? 'Quantité maximale atteinte pour cette box.'
              : result?.status === 'full'
              ? 'Ton panier est plein (10 lignes maximum).'
              : result && !result.ok
                ? 'Impossible d’ajouter cette box pour le moment.'
                : ''}
      </p>
    </fetcher.Form>
  );
}
