import { create } from 'zustand';

import { findBoxPlan, findTutorial, tutorialsOfBox } from '@/lib/catalogue';
import { levelForXp, xpIntoLevel } from '@/lib/mock/gamification';
import { themeById } from '@/lib/theme-style';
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

export type DownloadState = {
  status: 'idle' | 'downloading' | 'done';
  progress: number;
};

type ProgressionState = {
  stepsDone: Record<string, string[]>;
  xp: number;
  streakDays: number;
  unlockedBadgeIds: string[];
  downloads: Record<string, DownloadState>;
  ratings: Record<string, { stars: number; comment: string }>;
  hydrateSteps: (tutorialId: string, stepIds: string[]) => void;
  toggleStep: (tutorialId: string, stepId: string) => boolean;
  startDownload: (tutorialId: string) => void;
  rateBox: (boxId: string, stars: number, comment: string) => void;
  unlockBadge: (badgeId: string) => void;
};

export const useProgressionStore = create<ProgressionState>((set, get) => ({
  stepsDone: {},
  xp: 1240,
  streakDays: 12,
  unlockedBadgeIds: ['premiere-creation', 'trois-tutos', 'serie-7'],
  downloads: {},
  ratings: {},

  hydrateSteps: (tutorialId, stepIds) => {
    if (get().stepsDone[tutorialId]) return;
    set((state) => ({ stepsDone: { ...state.stepsDone, [tutorialId]: stepIds } }));
  },

  toggleStep: (tutorialId, stepId) => {
    const tutorial = findTutorial(catalogueData(), tutorialId);
    if (!tutorial) return false;

    const current = get().stepsDone[tutorialId] ?? [];
    const wasComplete = current.length === tutorial.stepsCount;
    const next = current.includes(stepId)
      ? current.filter((id) => id !== stepId)
      : [...current, stepId];
    const isComplete = next.length === tutorial.stepsCount;
    const justCompleted = isComplete && !wasComplete;

    set((state) => {
      const stepsDone = { ...state.stepsDone, [tutorialId]: next };
      let xp = state.xp;
      let unlockedBadgeIds = state.unlockedBadgeIds;

      if (justCompleted) {
        xp += tutorial.xp;
        const completedIds = Object.keys(stepsDone).filter((id) => isTutorialComplete(stepsDone, id));

        const toUnlock: string[] = [];
        if (!unlockedBadgeIds.includes('premiere-creation')) toUnlock.push('premiere-creation');
        if (completedIds.length >= 3 && !unlockedBadgeIds.includes('trois-tutos'))
          toUnlock.push('trois-tutos');
        const data = catalogueData();
        const themeIds = new Set(
          completedIds
            .map((id) => findTutorial(data, id))
            .filter(Boolean)
            .map((t) => themeById(findBoxPlan(data, t!.boxPlanId)?.theme ?? '').id),
        );
        if (themeIds.size >= 3 && !unlockedBadgeIds.includes('exploratrice'))
          toUnlock.push('exploratrice');
        if (toUnlock.length > 0) unlockedBadgeIds = [...unlockedBadgeIds, ...toUnlock];
      }

      return { stepsDone, xp, unlockedBadgeIds };
    });

    return justCompleted;
  },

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
      xp: state.xp + 20,
      unlockedBadgeIds:
        stars === 5 && !state.unlockedBadgeIds.includes('perfectionniste')
          ? [...state.unlockedBadgeIds, 'perfectionniste']
          : state.unlockedBadgeIds,
    }));
  },

  unlockBadge: (badgeId) => {
    set((state) =>
      state.unlockedBadgeIds.includes(badgeId)
        ? state
        : { unlockedBadgeIds: [...state.unlockedBadgeIds, badgeId] },
    );
  },
}));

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
  return Object.keys(stepsDone).filter((id) => isTutorialComplete(stepsDone, id)).length;
}

export { levelForXp, xpIntoLevel };
