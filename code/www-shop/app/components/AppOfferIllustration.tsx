import {BeeMascot} from '~/components/BeeMascot';

export function AppOfferIllustration() {
  return (
    <span
      aria-label="Illustration : l’abeille My Hobbees, mascotte de l’application"
      className="app-offer-illustration"
      role="img"
    >
      <svg
        aria-hidden="true"
        fill="none"
        focusable="false"
        stroke="var(--color-green)"
        strokeLinecap="round"
        strokeLinejoin="round"
        strokeWidth="1"
        viewBox="0 0 64 64"
      >
        <BeeMascot transform="translate(30 34) rotate(-10) scale(-3.2 3.2)" />
      </svg>
    </span>
  );
}
