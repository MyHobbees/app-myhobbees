import { ApiError } from '@/lib/api';
import { formatShipmentDate, type NextShipment } from '@/lib/shipments';

export type Difficulty = 'decouverte' | 'niveau1' | 'approfondissement';

export const difficultyOptions: Difficulty[] = ['decouverte', 'niveau1', 'approfondissement'];

export const DifficultyLabels: Record<Difficulty, string> = {
  decouverte: 'Découverte',
  niveau1: 'Intermédiaire',
  approfondissement: 'Approfondissement',
};

export const DifficultyDescriptions: Record<Difficulty, string> = {
  decouverte: 'Idéal pour débuter en douceur, sans prérequis.',
  niveau1: 'Le rythme standard, pour progresser pas à pas.',
  approfondissement: 'Projets ambitieux et techniques avancées.',
};

export function difficultyToLevel(difficulty: Difficulty): number {
  return difficultyOptions.indexOf(difficulty) + 1;
}

export function levelToDifficulty(level: number | null | undefined): Difficulty | null {
  return difficultyOptions[(level ?? 0) - 1] ?? null;
}

export type SelectorState =
  | { kind: 'unavailable'; message: string }
  | { kind: 'locked'; message: string; selected: Difficulty | null }
  | { kind: 'open'; message: string; selected: Difficulty | null; deadline: string };

export function selectorState(next: NextShipment | null | undefined, now: number): SelectorState {
  if (!next) {
    return {
      kind: 'unavailable',
      message: 'Aucune box à venir : le choix de la difficulté est disponible avec un abonnement box actif.',
    };
  }
  const selected = levelToDifficulty(next.box?.level);
  if (next.canChange) {
    return {
      kind: 'open',
      selected,
      deadline: next.changeDeadline,
      message: `S’applique à votre prochaine box uniquement. Modifiable jusqu’au ${formatShipmentDate(next.changeDeadline)}.`,
    };
  }
  const passed = now >= new Date(next.changeDeadline).getTime();
  return {
    kind: 'locked',
    selected,
    message: passed
      ? `Choix verrouillé, votre box part le ${formatShipmentDate(next.date)}. Il rouvrira après cet envoi.`
      : 'Le choix de la difficulté n’est pas disponible pour votre abonnement.',
  };
}

export function nextBoxErrorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    if (error.status === 0) return error.message;
    if (error.status === 404) return 'Aucun abonnement actif : impossible de changer la difficulté.';
    if (error.status === 409) {
      return 'Le délai de modification est dépassé ou votre abonnement ne permet pas ce choix.';
    }
  }
  return 'Impossible d’enregistrer votre choix. Réessayez.';
}
