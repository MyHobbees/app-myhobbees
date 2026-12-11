import type {ReactNode} from 'react';
import {DreamStepIcon} from '~/components/DreamStepIcon';

const STEPS = [
  {
    number: 1,
    title: 'Choisis tes envies',
    description: 'Indique les univers créatifs que tu aimerais découvrir.',
  },
  {
    number: 2,
    title: 'Reçois ta surprise',
    description: 'Nous préparons une box pensée pour te faire créer.',
  },
  {
    number: 3,
    title: 'Crée à ton rythme',
    description: 'Suis le guide, découvre et profite de ton moment créatif.',
  },
] as const;

export function HowItWorks({
  children,
  headingId,
}: {
  children?: ReactNode;
  headingId: string;
}) {
  return (
    <section className="dream-section" aria-labelledby={headingId}>
      <div className="dream-section-inner">
        <div className="section-heading centered">
          <p className="dream-eyebrow">Simple, doux et surprenant</p>
          <h2 className="dream-title" id={headingId}>
            Comment ça marche
          </h2>
          <p className="dream-intro">
            Chaque box est pensée comme un petit moment à toi : tu choisis
            tes envies, on prépare la surprise, tu crées à ton rythme.
          </p>
        </div>
        <ol className="dream-steps">
          <svg
            aria-hidden="true"
            className="dream-steps-path"
            fill="none"
            preserveAspectRatio="none"
            viewBox="0 0 1104 200"
          >
            <path
              d="M184 140 C 340 -20, 420 -20, 552 110 S 780 240, 920 80"
              stroke="var(--color-dream-path)"
              strokeDasharray="2 10"
              strokeLinecap="round"
              strokeWidth="2.5"
            />
          </svg>
          {STEPS.map((step) => (
            <li
              className={`dream-step dream-step--${step.number}`}
              key={step.number}
            >
              <span className="dream-step-circle">
                <span className="dream-step-badge">
                  <span className="dream-step-badge-inner">{step.number}</span>
                </span>
                <DreamStepIcon step={step.number} />
              </span>
              <h3 className="dream-step-title">{step.title}</h3>
              <p className="dream-step-text">{step.description}</p>
            </li>
          ))}
        </ol>
        {children}
      </div>
    </section>
  );
}
