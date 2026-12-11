import type {PlanTheme} from '~/lib/plans';

export type CheckoutRequest =
  | {type: 'one_off'; boxPlanId: number}
  | {type: 'subscription'; theme: PlanTheme | null};

const CHECKOUT_TIMEOUT_MS = 10000;

export async function createCheckoutSession(
  apiBaseUrl: string,
  request: CheckoutRequest,
): Promise<string | null> {
  if (!apiBaseUrl) return null;

  const body =
    request.type === 'one_off'
      ? {type: request.type, box_plan_id: request.boxPlanId}
      : {type: request.type, ...(request.theme ? {theme: request.theme} : {})};

  try {
    const response = await fetch(`${apiBaseUrl}/v1/checkout/session`, {
      method: 'POST',
      headers: {'Content-Type': 'application/json', Accept: 'application/json'},
      body: JSON.stringify(body),
      signal: AbortSignal.timeout(CHECKOUT_TIMEOUT_MS),
    });
    if (!response.ok) {
      throw new Error(`checkout session responded ${response.status}`);
    }
    const json: unknown = await response.json();
    const url = (json as {url?: unknown} | null)?.url;
    if (typeof url !== 'string' || !url) {
      throw new Error('checkout session returned no url');
    }
    return url;
  } catch (error) {
    console.error('checkout: session creation failed', error);
    return null;
  }
}
