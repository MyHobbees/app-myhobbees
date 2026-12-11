import {Link} from 'react-router';
import type {Route} from './+types/commande-annulee';
import {buildOpenGraphTags, canonicalUrl} from '~/lib/seo';

const TITLE = 'Commande annulée — My Hobbees';
const DESCRIPTION = 'Ton paiement a été annulé, aucune somme n’a été débitée.';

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
  return {
    canonicalUrl: canonicalUrl(request, '/commande-annulee'),
  };
}

export default function CommandeAnnulee() {
  return (
    <article
      className="editorial-page commande-annulee-page"
      aria-labelledby="commande-annulee-title"
    >
      <section className="page-width editorial-section">
        <div className="notice-callout">
          <div className="inner">
            <h1 id="commande-annulee-title">Paiement annulé</h1>
            <p>
              Aucune somme n’a été débitée. Tu peux reprendre ta commande ou
              ton abonnement quand tu veux.
            </p>
            <div className="commande-annulee-actions">
              <Link className="button button-primary" to="/abonnements">
                Voir les abonnements
              </Link>
              <Link className="button" to="/">
                Retour à l’accueil
              </Link>
            </div>
          </div>
        </div>
      </section>
    </article>
  );
}
