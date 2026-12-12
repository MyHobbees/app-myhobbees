import { create } from 'zustand';

import { progressApi, type CompleteStepResult, type Progress } from '@/lib/progress-api';
import { tutorialById, tutorialsByBox } from '@/lib/mock/tutorials';

export type DownloadState = {
  status: 'idle' | 'downloading' | 'done';
  progress: number;
};

export type Celebration = Pick<
  CompleteStepResult,
  'tutorialCompleted' | 'boxCompleted' | 'xpGained' | 'newBadges'
>;

type ProgressionState = {
  progress: Progress | null;
  stepsDone: Record<string, string[]>;
  lastTutorialId: string | null;
  celebration: Celebration | null;
  downloads: Record<string, DownloadState>;
  ratings: Record<string, { stars: number; comment: string }>;
  refresh: () => Promise<void>;
  completeStep: (tutorialId: string, stepId: string) => Promise<CompleteStepResult | null>;
  dismissCelebration: () => void;
  startDownload: (tutorialId: string) => void;
  rateBox: (boxId: string, stars: number, comment: string) => void;
};

export const useProgressionStore = create<ProgressionState>((set, get) => ({
  progress: null,
  stepsDone: {},
  lastTutorialId: null,
  celebration: null,
  downloads: {},
  ratings: {},

  refresh: async () => {
    try {
      set({ progress: await progressApi.me() });
    } catch {}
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
          tutorialCompleted: result.tutorialCompleted,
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

  startDownload: (tutorialId) => {
    const existing = get().downloads[tutorialId];
    if (existing && existing.status !== 'idle') return;

    set((state) => ({
      downloads: {
        ...state.downloads,
        [tutorialId]: { status: 'downloading', progress: 0 },
      },
    }));

    const interval = setInterval(() => {
      const download = get().downloads[tutorialId];
      if (!download || download.status !== 'downloading') {
        clearInterval(interval);
        return;
      }
      const progress = Math.min(1, download.progress + 0.06 + Math.random() * 0.05);
      set((state) => ({
        downloads: {
          ...state.downloads,
          [tutorialId]: progress >= 1 ? { status: 'done', progress: 1 } : { status: 'downloading', progress },
        },
      }));
      if (progress >= 1) clearInterval(interval);
    }, 180);
  },

  rateBox: (boxId, stars, comment) => {
    set((state) => ({
      ratings: { ...state.ratings, [boxId]: { stars, comment } },
    }));
  },
}));

export function tutorialProgress(stepsDone: Record<string, string[]>, tutorialId: string) {
  const tutorial = tutorialById(tutorialId);
  if (!tutorial || tutorial.steps.length === 0) return 0;
  return (stepsDone[tutorialId]?.length ?? 0) / tutorial.steps.length;
}

export function boxCompletion(stepsDone: Record<string, string[]>, boxId: string) {
  const boxTutorials = tutorialsByBox(boxId);
  if (boxTutorials.length === 0) return 0;
  const total = boxTutorials.reduce((sum, t) => sum + tutorialProgress(stepsDone, t.id), 0);
  return total / boxTutorials.length;
}

export function completedTutorialsCount(stepsDone: Record<string, string[]>) {
  return Object.entries(stepsDone).filter(([id, steps]) => {
    const t = tutorialById(id);
    return t && steps.length === t.steps.length;
  }).length;
}
