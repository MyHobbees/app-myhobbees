export const CART_MAX_LINES = 10;
export const CART_MIN_QUANTITY = 1;
export const CART_MAX_QUANTITY = 10;

export interface CartLine {
  box_plan_id: number;
  quantity: number;
}

export type AddToCartStatus = 'added' | 'full' | 'max';

export function parseCartLines(raw: unknown): CartLine[] {
  if (!Array.isArray(raw)) return [];
  const lines: CartLine[] = [];
  for (const item of raw) {
    if (!item || typeof item !== 'object') continue;
    const {box_plan_id: id, quantity} = item as Record<string, unknown>;
    if (
      typeof id !== 'number' ||
      !Number.isInteger(id) ||
      id <= 0 ||
      typeof quantity !== 'number' ||
      !Number.isInteger(quantity) ||
      quantity < CART_MIN_QUANTITY ||
      quantity > CART_MAX_QUANTITY ||
      lines.some((line) => line.box_plan_id === id)
    ) {
      continue;
    }
    lines.push({box_plan_id: id, quantity});
    if (lines.length === CART_MAX_LINES) break;
  }
  return lines;
}

export function addToCart(
  lines: readonly CartLine[],
  boxPlanId: number,
): {lines: CartLine[]; status: AddToCartStatus} {
  const existing = lines.find((line) => line.box_plan_id === boxPlanId);
  if (existing) {
    if (existing.quantity >= CART_MAX_QUANTITY) {
      return {lines: [...lines], status: 'max'};
    }
    return {
      lines: lines.map((line) =>
        line === existing
          ? {
              ...line,
              quantity: Math.min(line.quantity + 1, CART_MAX_QUANTITY),
            }
          : line,
      ),
      status: 'added',
    };
  }
  if (lines.length >= CART_MAX_LINES) {
    return {lines: [...lines], status: 'full'};
  }
  return {
    lines: [...lines, {box_plan_id: boxPlanId, quantity: CART_MIN_QUANTITY}],
    status: 'added',
  };
}

export function removeFromCart(
  lines: readonly CartLine[],
  boxPlanId: number,
): CartLine[] {
  return lines.filter((line) => line.box_plan_id !== boxPlanId);
}

export function setCartQuantity(
  lines: readonly CartLine[],
  boxPlanId: number,
  quantity: number,
): CartLine[] {
  if (quantity < CART_MIN_QUANTITY) return removeFromCart(lines, boxPlanId);
  const clamped = Math.min(quantity, CART_MAX_QUANTITY);
  return lines.map((line) =>
    line.box_plan_id === boxPlanId ? {...line, quantity: clamped} : line,
  );
}

export function cartCount(lines: readonly CartLine[]): number {
  return lines.reduce((sum, line) => sum + line.quantity, 0);
}

export function cartTotalCents(
  lines: readonly CartLine[],
  priceCentsByPlanId: ReadonlyMap<number, number>,
): number {
  return lines.reduce(
    (sum, line) =>
      sum + (priceCentsByPlanId.get(line.box_plan_id) ?? 0) * line.quantity,
    0,
  );
}
