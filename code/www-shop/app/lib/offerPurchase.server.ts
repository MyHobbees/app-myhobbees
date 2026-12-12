import {fetchCheckoutEnabled} from '~/lib/checkout';
import {apiBaseUrl} from '~/lib/env';
import {
  fetchPublicSubscriptionPlans,
  subscriptionPlanForKind,
  type OfferPurchase,
  type SubscriptionKind,
} from '~/lib/plans';

export async function loadOfferPurchase(
  kind: SubscriptionKind,
): Promise<OfferPurchase | null> {
  const baseUrl = apiBaseUrl();
  const result = await fetchPublicSubscriptionPlans(
    baseUrl,
    await fetchCheckoutEnabled(baseUrl),
  );
  const plan = result.ok
    ? subscriptionPlanForKind(result.plans, kind)
    : undefined;
  return plan ? {planId: plan.id, priceCents: plan.priceCents} : null;
}
