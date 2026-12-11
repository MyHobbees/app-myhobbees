import {Link, useLoaderData} from 'react-router';
import {ArrowLeft} from 'lucide-react';
import type {Route} from './+types/policies.$handle';
import {rootShareTags} from '~/lib/seo';
import {findPolicy} from '~/lib/policies';
import {EditorialHero} from '~/components/EditorialHero';

export const meta: Route.MetaFunction = ({data, matches}) => {
  return [
    {title: `${data?.policy.title ?? 'Politique'} | My Hobbees`},
    ...rootShareTags(matches),
  ];
};

export async function loader({params}: Route.LoaderArgs) {
  const policy = findPolicy(params.handle);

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
        description="Les informations légales et contractuelles de My Hobbees."
        headingId="policy-title"
        title={policy.title}
      />
      <section className="page-width policy-content">
        <Link className="text-link policy-back-link" to="/policies">
          <ArrowLeft aria-hidden="true" />
          Retour aux informations légales
        </Link>
        <div className="policy-body">
          <p>Ce document sera publié ici prochainement.</p>
        </div>
      </section>
    </article>
  );
}
