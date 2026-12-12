import {useState} from 'react';
import {AddToCartButton} from '~/components/AddToCartButton';
import {formatPrice} from '~/lib/plans';

export interface LevelOption {
  id: number;
  level: number;
  priceCents: number;
}

export function BoxLevelPurchase({
  boxSlug,
  levels,
  onAdd,
}: {
  boxSlug: string;
  levels: readonly LevelOption[];
  onAdd?: (level: number) => void;
}) {
  const [selectedId, setSelectedId] = useState(levels[0].id);
  const selected = levels.find((option) => option.id === selectedId) ?? levels[0];

  return (
    <>
      <fieldset className="level-picker">
        <legend>Niveau</legend>
        {levels.map((option) => (
          <label className="level-option" key={option.id}>
            <input
              checked={option.id === selected.id}
              name={`level-${boxSlug}`}
              onChange={() => setSelectedId(option.id)}
              type="radio"
              value={option.id}
            />
            <span className="level-option-label">Niveau {option.level}</span>
            <span className="level-option-price">
              {formatPrice(option.priceCents)}
            </span>
          </label>
        ))}
      </fieldset>
      <p className="product-item-price">{formatPrice(selected.priceCents)}</p>
      <AddToCartButton
        boxPlanId={selected.id}
        className="button button-primary product-item-cta"
        onAdd={() => onAdd?.(selected.level)}
      />
    </>
  );
}
