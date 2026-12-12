import {data, Form, redirect, useActionData, useLoaderData, useNavigation} from 'react-router';
import type {Route} from './+types/gerer-mon-abonnement';
import {apiBaseUrl} from '~/lib/env';

const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const API_TIMEOUT_MS = 10000;

type ActionResponse = {ok: true} | {ok: false; error: string};

export const meta: Route.MetaFunction = () => [
  {title: 'Gérer mon abonnement — My Hobbees'},
  {name: 'robots', content: 'noindex'},
  {name: 'referrer', content: 'no-referrer'},
];

export async function loader({request}: Route.LoaderArgs) {
  const token = new URL(request.url).searchParams.get('token') ?? '';
  return {token};
}

async function postJson(path: string, body: unknown) {
  return fetch(`${apiBaseUrl()}${path}`, {
    method: 'POST',
    headers: {'Content-Type': 'application/json', Accept: 'application/json'},
    body: JSON.stringify(body),
    signal: AbortSignal.timeout(API_TIMEOUT_MS),
  });
}

export async function action({request}: Route.ActionArgs) {
  const formData = await request.formData();

  if (formData.get('intent') === 'open') {
    const token = String(formData.get('token') ?? '');
    try {
      const response = await postJson('/v1/customer-portal/session', {token});
      if (response.status === 404) {
        return data<ActionResponse>(
          {
            ok: false,
            error:
              'Ce lien est invalide, expiré ou déjà utilisé. Demande un nouveau lien.',
          },
          {status: 404},
        );
      }
      if (!response.ok) {
        throw new Error(`portal session responded ${response.status}`);
      }
      const json: unknown = await response.json();
      const url = (json as {url?: unknown} | null)?.url;
      if (typeof url !== 'string' || !url) {
        throw new Error('portal session returned no url');
      }
      return redirect(url);
    } catch (error) {
      console.error('gerer-mon-abonnement: portal session failed', error);
      return data<ActionResponse>(
        {ok: false, error: 'Le portail est indisponible. Réessaie dans quelques instants.'},
        {status: 502},
      );
    }
  }

  const email = String(formData.get('email') ?? '').trim();
  if (!EMAIL_PATTERN.test(email)) {
    return data<ActionResponse>(
      {ok: false, error: 'Merci de renseigner un email valide.'},
      {status: 400},
    );
  }
  try {
    const response = await postJson('/v1/customer-portal/request', {email});
    if (!response.ok) {
      throw new Error(`portal request responded ${response.status}`);
    }
  } catch (error) {
    console.error('gerer-mon-abonnement: link request failed', error);
    return data<ActionResponse>(
      {ok: false, error: 'La demande a échoué. Réessaie dans quelques instants.'},
      {status: 502},
    );
  }
  return data<ActionResponse>({ok: true});
}

export default function GererMonAbonnement() {
  const {token} = useLoaderData<typeof loader>();
  const actionData = useActionData<ActionResponse>();
  const {state} = useNavigation();
  const submitting = state !== 'idle';

  return (
    <article
      className="editorial-page me-prevenir-page"
      aria-labelledby="portal-title"
    >
      <section className="me-prevenir-hero">
        <h1 className="me-prevenir-title" id="portal-title">
          Gérer mon abonnement
        </h1>
        <div className="me-prevenir-card">
          {token ? (
            <Form className="me-prevenir-form" method="post">
              <input name="intent" type="hidden" value="open" />
              <input name="token" type="hidden" value={token} />
              <p className="me-prevenir-intro">
                Ouvre ton espace sécurisé pour modifier ton moyen de paiement,
                consulter tes factures, mettre en pause ou résilier.
              </p>
              {actionData && !actionData.ok ? (
                <p className="me-prevenir-form-error" role="alert">
                  {actionData.error}
                </p>
              ) : null}
              <button
                className="button button-primary me-prevenir-submit"
                disabled={submitting}
                type="submit"
              >
                {submitting ? 'Ouverture…' : 'Ouvrir mon espace abonné'}
              </button>
            </Form>
          ) : actionData?.ok ? (
            <div className="notice-callout me-prevenir-confirmation">
              <div className="inner">
                <h2>Vérifie ta boîte mail</h2>
                <p>
                  Si ce compte existe, tu vas recevoir un email avec un lien
                  sécurisé valable 30 minutes.
                </p>
              </div>
            </div>
          ) : (
            <Form className="me-prevenir-form" method="post">
              <p className="me-prevenir-intro">
                Saisis l’email utilisé pour ton abonnement : on t’envoie un
                lien sécurisé pour accéder à ton espace.
              </p>
              <label className="me-prevenir-field-body">
                <span>Email</span>
                <input
                  autoComplete="email"
                  className="me-prevenir-input"
                  name="email"
                  placeholder="ton@email.fr"
                  required
                  type="email"
                />
              </label>
              {actionData && !actionData.ok ? (
                <p className="me-prevenir-form-error" role="alert">
                  {actionData.error}
                </p>
              ) : null}
              <button
                className="button button-primary me-prevenir-submit"
                disabled={submitting}
                type="submit"
              >
                {submitting ? 'Envoi…' : 'Recevoir mon lien'}
              </button>
            </Form>
          )}
        </div>
      </section>
    </article>
  );
}
