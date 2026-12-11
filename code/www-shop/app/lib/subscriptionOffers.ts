import type {LucideIcon} from 'lucide-react';
import {
  BookOpen,
  CirclePlay,
  Gift,
  Package,
  Scissors,
  Smartphone,
  Sparkles,
  Star,
  TrendingUp,
  Users,
} from 'lucide-react';
import boxCrochetMateriel from '~/assets/box-crochet-materiel.webp';
import boxCrochetPeluche from '~/assets/box-crochet-peluche.webp';

export type SubscriptionOfferSlug = 'box-creative' | 'box-app' | 'app-only';

export interface SubscriptionOfferMedia {
  alt: string;
  caption?: string;
  src: string;
}

export interface SubscriptionOfferIncludedItem {
  icon: LucideIcon;
  label: string;
}

export interface SubscriptionOfferEstimatedPrice {
  amount: string;
  intervalLabel: string;
}

export interface SubscriptionOfferAppFeature {
  description: string;
  icon: LucideIcon;
  title: string;
}

export interface SubscriptionOfferAppExperience {
  disclaimer: string;
  features: readonly SubscriptionOfferAppFeature[];
  title: string;
}

export interface SubscriptionOfferEditorial {
  description: string;
  title: string;
}

export interface SubscriptionOfferPrice {
  amount: string;
  compareAtAmount?: string;
  currencyCode: string;
  intervalLabel: string;
}

export interface SubscriptionOffer {
  appExperience?: SubscriptionOfferAppExperience;
  badge: string;
  cadence: string;
  editorial?: SubscriptionOfferEditorial;
  estimatedPrice: SubscriptionOfferEstimatedPrice;
  included: readonly SubscriptionOfferIncludedItem[];
  includedMedia?: SubscriptionOfferMedia;
  label?: string;
  media?: SubscriptionOfferMedia;
  showsExamples: boolean;
  price?: SubscriptionOfferPrice;
  purchaseNext: string;
  purchaseNote: string;
  seo: {description: string; title: string};
  slug: SubscriptionOfferSlug;
  tagline: string;
  title: string;
}

export const SUBSCRIPTION_OFFERS: Record<SubscriptionOfferSlug, SubscriptionOffer> = {
  'box-creative': {
    badge: 'L’ESSENTIEL',
    cadence: 'Une box créative surprise chaque mois',
    editorial: {
      title: 'Une parenthèse créative livrée chez toi',
      description:
        'Tu n’as pas besoin de chercher quoi acheter ni comment commencer. Nous préparons une box pensée pour t’accompagner dans une nouvelle activité, à ton rythme.',
    },
    estimatedPrice: {
      amount: '30 €',
      intervalLabel: '/ mois, tarif prévisionnel',
    },
    included: [
      {icon: Package, label: 'Le matériel nécessaire'},
      {icon: Scissors, label: 'Les outils adaptés à l’activité'},
      {icon: BookOpen, label: 'Un guide pas à pas'},
      {icon: Gift, label: 'Une petite surprise My Hobbees'},
    ],
    includedMedia: {
      alt: 'Box Crochet ouverte avec pelotes, crochet et accessoires',
      src: boxCrochetMateriel,
    },
    media: {
      alt: 'Box Crochet ouverte avec pelotes, crochet et accessoires, et une peluche abeille en crochet posée en dessous',
      caption: 'Exemple : box Crochet',
      src: boxCrochetPeluche,
    },
    purchaseNext:
      'Abonne-toi et reçois ta première box créative surprise chez toi.',
    purchaseNote:
      'Paiement sécurisé par Stripe. Une box surprise livrée chaque mois.',
    seo: {
      title: 'Box créative surprise — My Hobbees',
      description:
        'Découvre la formule Box créative surprise My Hobbees : une activité créative, du matériel inclus et un guide pas à pas chaque mois.',
    },
    showsExamples: true,
    slug: 'box-creative',
    tagline:
      'Chaque mois, une nouvelle activité créative livrée chez toi, avec le matériel et le guide pas à pas. Tu n’as rien à chercher.',
    title: 'Box créative surprise',
  },
  'box-app': {
    appExperience: {
      title: 'L’expérience continue dans l’application',
      disclaimer:
        'L’application My Hobbees est actuellement en cours de développement. L’accès sera activé avec ton abonnement lors de sa disponibilité.',
      features: [
        {
          icon: CirclePlay,
          title: 'Tutoriels vidéo',
          description:
            'Retrouve les gestes, explications et astuces pour avancer à ton rythme.',
        },
        {
          icon: TrendingUp,
          title: 'Suivi de progression',
          description: 'Garde une trace de tes créations et de ce que tu as appris.',
        },
        {
          icon: Users,
          title: 'Communauté',
          description: 'Échange avec d’autres personnes qui découvrent et créent.',
        },
        {
          icon: Sparkles,
          title: 'Défis créatifs',
          description: 'Trouve de nouvelles idées et garde l’envie d’essayer.',
        },
      ],
    },
    badge: 'L’EXPÉRIENCE COMPLÈTE',
    cadence: 'Une box créative surprise chaque mois + accès à l’application',
    estimatedPrice: {
      amount: '35 €',
      intervalLabel: '/ mois, tarif prévisionnel',
    },
    included: [
      {icon: Package, label: 'Tout ce qui est inclus dans la box créative'},
      {icon: CirclePlay, label: 'Tutoriels vidéo pas à pas'},
      {icon: TrendingUp, label: 'Suivi de ta progression'},
      {icon: Users, label: 'Accès à la communauté'},
      {icon: Sparkles, label: 'Défis et inspirations créatives'},
      {icon: Star, label: 'Contenus exclusifs liés à ton activité'},
    ],
    label: 'Le plus complet',
    media: {
      alt: 'Box Crochet ouverte avec pelotes, crochet et accessoires, et une peluche abeille en crochet posée en dessous',
      caption: 'Exemple : box Crochet',
      src: boxCrochetPeluche,
    },
    purchaseNext:
      'Abonne-toi pour recevoir une box surprise chaque mois et accéder à l’application.',
    purchaseNote:
      'Paiement sécurisé par Stripe. Une box surprise livrée chaque mois, avec l’accès à l’application.',
    seo: {
      title: 'Box + accès à l’application — My Hobbees',
      description:
        'Profite de la formule complète My Hobbees : une box créative surprise chaque mois, des tutoriels vidéo, une communauté et des contenus exclusifs.',
    },
    showsExamples: true,
    slug: 'box-app',
    tagline:
      'Reçois ta box créative surprise et prolonge l’expérience dans l’application My Hobbees.',
    title: 'Box + accès à l’application',
  },
  'app-only': {
    badge: '100% APPLICATION',
    cadence: 'Accès continu à l’application, sans box mensuelle',
    editorial: {
      title: 'Apprends à ton rythme, sans attendre la prochaine box',
      description:
        'Envie d’avancer tout de suite ? Le parcours d’apprentissage te donne accès à toutes les ressources de l’application My Hobbees, sans attendre l’envoi d’une box.',
    },
    estimatedPrice: {
      amount: '10 €',
      intervalLabel: '/ mois, tarif prévisionnel',
    },
    included: [
      {icon: Smartphone, label: 'Accès complet à l’application My Hobbees'},
      {icon: CirclePlay, label: 'Tutoriels vidéo pas à pas'},
      {icon: TrendingUp, label: 'Suivi de ta progression'},
      {icon: Users, label: 'Accès à la communauté créative'},
      {icon: Sparkles, label: 'Défis et inspirations créatives chaque mois'},
      {icon: Star, label: 'Contenus exclusifs liés à chaque activité'},
    ],
    purchaseNext:
      'Abonne-toi et accède à l’application My Hobbees, sans box à recevoir.',
    purchaseNote:
      'Paiement sécurisé par Stripe. Aucune box n’est expédiée avec cette offre.',
    seo: {
      title: 'Parcours d’apprentissage — My Hobbees',
      description:
        'Découvre le parcours d’apprentissage My Hobbees : l’application, ses tutoriels vidéo et sa communauté, sans box mensuelle.',
    },
    showsExamples: false,
    slug: 'app-only',
    tagline:
      'Progresse à ton rythme grâce à l’application My Hobbees, sans recevoir de box physique.',
    title: 'Parcours d’apprentissage',
  },
};
