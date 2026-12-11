import {Link, useLoaderData} from 'react-router';
import {ArrowLeft} from 'lucide-react';
import type {Route} from './+types/policies.$handle';
import {rootShareTags} from '~/lib/seo';
import {type Shop} from '@shopify/hydrogen/storefront-api-types';
import {EditorialHero} from '~/components/EditorialHero';

type SelectedPolicies = keyof Pick<
  Shop,
  'privacyPolicy' | 'shippingPolicy' | 'termsOfService' | 'refundPolicy'
>;

export const meta: Route.MetaFunction = ({data, matches}) => {
  return [
    {title: `${data?.policy.title ?? 'Politique'} | My Hobbees`},
    ...rootShareTags(matches),
  ];
};

export async function loader({params, context}: Route.LoaderArgs) {
  if (!params.handle) {
    throw new Response('No handle was passed in', {status: 404});
  }

  const policyName = params.handle.replace(
    /-([a-z])/g,
    (_: unknown, m1: string) => m1.toUpperCase(),
  ) as SelectedPolicies;

  const data = await context.storefront.query(POLICY_CONTENT_QUERY, {
    variables: {
      privacyPolicy: false,
      shippingPolicy: false,
      termsOfService: false,
      refundPolicy: false,
      [policyName]: true,
      language: context.storefront.i18n?.language,
    },
  });

  const policy = data.shop?.[policyName];

  if (!policy) {
    throw new Response('Could not find the policy', {status: 404});
  }

  return {policy};
}

export default function Policy() {
  const {policy} = useLoaderData<typeof loader>();

  return (
    <article className="editorial-page policy-page" aria-labelledby="policy-title">
      <EditorialHero
        description="Les informations légales et contractuelles de la boutique My Hobbees."
        headingId="policy-title"
        title={policy.title}
      />
      <section className="page-width policy-content">
        <Link className="text-link policy-back-link" to="/policies">
          <ArrowLeft aria-hidden="true" />
          Retour aux informations légales
        </Link>
        <div
          className="policy-body"
          dangerouslySetInnerHTML={{__html: policy.body}}
        />
      </section>
    </article>
  );
}

// NOTE: https://shopify.dev/docs/api/storefront/latest/objects/Shop
const POLICY_CONTENT_QUERY = `#graphql
  fragment Policy on ShopPolicy {
    body
    handle
    id
    title
    url
  }
  query Policy(
    $country: CountryCode
    $language: LanguageCode
    $privacyPolicy: Boolean!
    $refundPolicy: Boolean!
    $shippingPolicy: Boolean!
    $termsOfService: Boolean!
  ) @inContext(language: $language, country: $country) {
    shop {
      privacyPolicy @include(if: $privacyPolicy) {
        ...Policy
      }
      shippingPolicy @include(if: $shippingPolicy) {
        ...Policy
      }
      termsOfService @include(if: $termsOfService) {
        ...Policy
      }
      refundPolicy @include(if: $refundPolicy) {
        ...Policy
      }
    }
  }
` as const;
