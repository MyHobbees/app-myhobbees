import { create } from 'zustand';

import { findTutorial, tutorialsOfBox } from '@/lib/catalogue';
import { progressApi, type CompleteStepResult, type Progress } from '@/lib/progress-api';
import { useAuthStore } from '@/stores/use-auth-store';
import { useCatalogueStore } from '@/stores/use-catalogue-store';

function catalogueData() {
  return useCatalogueStore.getState().data;
}

function isTutorialComplete(stepsDone: Record<string, string[]>, tutorialId: string) {
  const tutorial = findTutorial(catalogueData(), tutorialId);
  if (!tutorial) return false;
  if (tutorial.status === 'completed') return true;
  return tutorial.stepsCount > 0 && (stepsDone[tutorialId]?.length ?? 0) >= tutorial.stepsCount;
}

export type Celebration = Pick<
  CompleteStepResult,
  'tutorialCompleted' | 'boxCompleted' | 'xpGained' | 'newBadges'
>;

type ProgressionState = {
  progress: Progress | null;
  stepsDone: Record<string, string[]>;
  lastTutorialId: string | null;
  celebration: Celebration | null;
  ratings: Record<string, { stars: number; comment: string }>;
  refresh: () => Promise<void>;
  hydrateSteps: (tutorialId: string, stepIds: string[]) => void;
  completeStep: (tutorialId: string, stepId: string) => Promise<CompleteStepResult | null>;
  dismissCelebration: () => void;
  rateBox: (boxId: string, stars: number, comment: string) => Promise<void>;
};

export const useProgressionStore = create<ProgressionState>((set, get) => ({
  progress: null,
  stepsDone: {},
  lastTutorialId: null,
  celebration: null,
  ratings: {},

  refresh: async () => {
    try {
      set({ progress: await progressApi.me() });
    } catch {}
  },

  hydrateSteps: (tutorialId, stepIds) => {
    if (get().stepsDone[tutorialId]) return;
    set((state) => ({ stepsDone: { ...state.stepsDone, [tutorialId]: stepIds } }));
  },

  completeStep: async (tutorialId, stepId) => {
    const before = get().stepsDone[tutorialId] ?? [];
    if (before.includes(stepId)) return null;

    set((state) => ({
      stepsDone: { ...state.stepsDone, [tutorialId]: [...before, stepId] },
      lastTutorialId: tutorialId,
    }));

    let result: CompleteStepResult;
    try {
      result = await progressApi.completeStep(tutorialId, stepId);
    } catch (error) {
      set((state) => ({
        stepsDone: {
          ...state.stepsDone,
          [tutorialId]: (state.stepsDone[tutorialId] ?? []).filter((id) => id !== stepId),
        },
      }));
      throw error;
    }

    if ((result.justCompleted && result.tutorialCompleted) || result.newBadges.length > 0) {
      set({
        celebration: {
          tutorialCompleted: result.justCompleted && result.tutorialCompleted,
          boxCompleted: result.boxCompleted,
          xpGained: result.xpGained,
          newBadges: result.newBadges,
        },
      });
    }
    await get().refresh();
    return result;
  },

  dismissCelebration: () => set({ celebration: null }),

  rateBox: async (boxId, stars, comment) => {
    const saved = await progressApi.rateBox(boxId, stars, comment);
    set((state) => ({
      ratings: { ...state.ratings, [boxId]: { stars: saved.stars, comment: saved.comment ?? '' } },
    }));
    await get().refresh();
  },
}));

useAuthStore.subscribe((state, previous) => {
  if (previous.token && !state.token) useProgressionStore.setState({ ratings: {} });
});

export function boxRating(
  local: { stars: number; comment: string } | undefined,
  box: { myRating: { stars: number; comment: string | null } | null } | undefined,
) {
  if (local) return local;
  return box?.myRating ? { stars: box.myRating.stars, comment: box.myRating.comment ?? '' } : undefined;
}

export function tutorialProgress(stepsDone: Record<string, string[]>, tutorialId: string) {
  const tutorial = findTutorial(catalogueData(), tutorialId);
  if (!tutorial || tutorial.stepsCount === 0) return 0;
  if (tutorial.status === 'completed' && !stepsDone[tutorialId]) return 1;
  return Math.min(1, (stepsDone[tutorialId]?.length ?? 0) / tutorial.stepsCount);
}

export function boxCompletion(stepsDone: Record<string, string[]>, boxId: string | number) {
  const boxTutorials = tutorialsOfBox(catalogueData(), Number(boxId));
  if (boxTutorials.length === 0) return 0;
  const total = boxTutorials.reduce((sum, t) => sum + tutorialProgress(stepsDone, String(t.id)), 0);
  return total / boxTutorials.length;
}

export function completedTutorialsCount(stepsDone: Record<string, string[]>) {
  const ids = new Set([
    ...Object.keys(stepsDone),
    ...(catalogueData()?.tutorials ?? []).map((t) => String(t.id)),
  ]);
  return [...ids].filter((id) => isTutorialComplete(stepsDone, id)).length;
}
