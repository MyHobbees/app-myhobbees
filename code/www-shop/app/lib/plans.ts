
export const PLAN_THEMES = [
  'crochet',
  'couture',
  'peinture',
  'tricot',
  'broderie',
  'macrame',
] as const;

export type PlanTheme = (typeof PLAN_THEMES)[number];

export const THEME_LABELS: Record<PlanTheme, string> = {
  crochet: 'Crochet',
  couture: 'Couture',
  peinture: 'Peinture',
  tricot: 'Tricot',
  broderie: 'Broderie',
  macrame: 'Macramé',
};

export const SUBSCRIPTION_KINDS = ['box', 'box_app', 'app_only'] as const;

export type SubscriptionKind = (typeof SUBSCRIPTION_KINDS)[number];

export const SUBSCRIPTION_KIND_LABELS: Record<SubscriptionKind, string> = {
  box: 'Box créative',
  box_app: 'Box + App',
  app_only: 'App seule',
};

export interface BoxPlan {
  description: string | null;
  id: number;
  level: number;
  name: string;
  priceCents: number;
  slug: string;
  theme: PlanTheme;
}

export interface SubscriptionPlan {
  frequency: string;
  id: number;
  kind: SubscriptionKind;
  name: string;
  priceCents: number;
}

export interface OfferPurchase {
  planId: number;
  priceCents: number;
}

export type PlansResult<T> = {ok: true; plans: T[]} | {ok: false};

const API_TIMEOUT_MS = 5000;

function isTheme(value: unknown): value is PlanTheme {
  return PLAN_THEMES.includes(value as PlanTheme);
}

function parseBoxPlan(raw: unknown): BoxPlan | null {
  if (!raw || typeof raw !== 'object') return null;
  const row = raw as Record<string, unknown>;
  if (
    typeof row.id !== 'number' ||
    !isTheme(row.theme) ||
    typeof row.level !== 'number' ||
    typeof row.name !== 'string' ||
    typeof row.slug !== 'string' ||
    typeof row.price_cents !== 'number'
  ) {
    return null;
  }
  return {
    id: row.id,
    theme: row.theme,
    level: row.level,
    name: row.name,
    slug: row.slug,
    description: typeof row.description === 'string' ? row.description : null,
    priceCents: row.price_cents,
  };
}

function parseSubscriptionPlan(raw: unknown): SubscriptionPlan | null {
  if (!raw || typeof raw !== 'object') return null;
  const row = raw as Record<string, unknown>;
  if (
    typeof row.id !== 'number' ||
    !SUBSCRIPTION_KINDS.includes(row.kind as SubscriptionKind) ||
    typeof row.name !== 'string' ||
    typeof row.frequency !== 'string' ||
    typeof row.price_cents !== 'number'
  ) {
    return null;
  }
  return {
    id: row.id,
    kind: row.kind as SubscriptionKind,
    name: row.name,
    frequency: row.frequency,
    priceCents: row.price_cents,
  };
}

async function fetchPublicPlans<T>(
  apiBaseUrl: string,
  path: string,
  parse: (raw: unknown) => T | null,
): Promise<PlansResult<T>> {
  if (!apiBaseUrl) return {ok: false};
  try {
    const response = await fetch(`${apiBaseUrl}${path}`, {
      headers: {Accept: 'application/json'},
      signal: AbortSignal.timeout(API_TIMEOUT_MS),
    });
    if (!response.ok) throw new Error(`${path} responded ${response.status}`);
    const body: unknown = await response.json();
    if (!Array.isArray(body)) throw new Error(`${path} returned a non-list`);
    const plans = body.map(parse);
    if (plans.some((plan) => plan === null)) {
      throw new Error(`${path} returned an unexpected plan shape`);
    }
    return {ok: true, plans: plans as T[]};
  } catch (error) {
    console.error('plans: public plans fetch failed', error);
    return {ok: false};
  }
}

export async function fetchPublicBoxPlans(
  apiBaseUrl: string,
  checkoutEnabled: boolean,
): Promise<PlansResult<BoxPlan>> {
  if (!checkoutEnabled) return {ok: false};
  return fetchPublicPlans(apiBaseUrl, '/v1/box-plans/public', parseBoxPlan);
}

export async function fetchPublicSubscriptionPlans(
  apiBaseUrl: string,
  checkoutEnabled: boolean,
): Promise<PlansResult<SubscriptionPlan>> {
  if (!checkoutEnabled) return {ok: false};
  return fetchPublicPlans(
    apiBaseUrl,
    '/v1/subscription-plans/public',
    parseSubscriptionPlan,
  );
}

export function formatPrice(priceCents: number): string {
  const euros = priceCents / 100;
  const hasCents = priceCents % 100 !== 0;
  return `${new Intl.NumberFormat('fr-FR', {
    minimumFractionDigits: hasCents ? 2 : 0,
    maximumFractionDigits: 2,
  }).format(euros)} €`;
}

export function subscriptionPlanForKind(
  plans: readonly SubscriptionPlan[],
  kind: SubscriptionKind,
): SubscriptionPlan | undefined {
  return plans.find((plan) => plan.kind === kind);
}

export function boxPlansForTheme(
  plans: readonly BoxPlan[],
  theme: string,
): BoxPlan[] {
  return plans
    .filter((plan) => plan.theme === theme)
    .sort((a, b) => a.level - b.level || a.id - b.id);
}
