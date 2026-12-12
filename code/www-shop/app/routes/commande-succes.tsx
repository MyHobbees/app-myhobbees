import {data, Link, useLoaderData} from 'react-router';
import type {Route} from './+types/commande-succes';
import {clearCartCookie} from '~/lib/cart.server';
import {buildOpenGraphTags, canonicalUrl} from '~/lib/seo';

const TITLE = 'Commande reçue — My Hobbees';
const DESCRIPTION = 'Ta commande a bien été transmise à Stripe, confirmation en cours.';

export const meta: Route.MetaFunction = ({data}) => [
  {title: TITLE},
  {name: 'description', content: DESCRIPTION},
  ...(data?.canonicalUrl
    ? [
        {tagName: 'link' as const, rel: 'canonical', href: data.canonicalUrl},
        ...buildOpenGraphTags({
          title: TITLE,
          description: DESCRIPTION,
          url: data.canonicalUrl,
          type: 'website',
        }),
      ]
    : []),
];

export async function loader({request}: Route.LoaderArgs) {
  const url = new URL(request.url);
  return data(
    {
      sessionId: url.searchParams.get('session_id'),
      canonicalUrl: canonicalUrl(request, '/commande-succes'),
    },
    {headers: {'Set-Cookie': await clearCartCookie()}},
  );
}

// No API call here on purpose: the order/subscription is created
// asynchronously by the Stripe webhook (POST /v1/webhooks/stripe), not by
// this redirect, so this page must not claim the purchase is already
// active — see GitHub #27.
export default function CommandeSucces() {
  const {sessionId} = useLoaderData<typeof loader>();

  return (
    <article
      className="editorial-page commande-succes-page"
      aria-labelledby="commande-succes-title"
    >
      <section className="page-width editorial-section">
        <div className="notice-callout">
          <div className="inner">
            <h1 id="commande-succes-title">Merci, confirmation en cours !</h1>
            <p>
              Ton paiement a bien été reçu par Stripe. Nous finalisons ta
              commande ou ton abonnement — tu recevras un email de
              confirmation dans quelques instants.
            </p>
            {sessionId ? (
              <p className="commande-succes-reference">
                Référence&nbsp;: <code>{sessionId}</code>
              </p>
            ) : null}
            <Link className="button button-primary" to="/">
              Retour à l’accueil
            </Link>
          </div>
        </div>
      </section>
    </article>
  );
}
