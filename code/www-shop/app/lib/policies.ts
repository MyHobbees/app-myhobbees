export interface Policy {
  handle: string;
  title: string;
}

export const POLICIES: readonly Policy[] = [
  {handle: 'terms-of-service', title: 'Conditions générales de vente'},
  {handle: 'refund-policy', title: 'Politique de remboursement'},
  {handle: 'shipping-policy', title: 'Politique de livraison'},
  {handle: 'privacy-policy', title: 'Politique de confidentialité'},
];

export function findPolicy(handle: string | undefined): Policy | undefined {
  return POLICIES.find((policy) => policy.handle === handle);
}
