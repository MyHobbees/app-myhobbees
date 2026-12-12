import { apiRequest } from '@/lib/api';

export type ApiBadge = {
  id: string;
  title: string;
  description: string;
  unlocked: boolean;
  unlockedAt: string | null;
};

export type WeekDay = { date: string; active: boolean };

export type Progress = {
  points: number;
  level: number;
  xpIntoLevel: number;
  nextLevelAt: number;
  xpToNextLevel: number;
  streak: number;
  weeklyActivity: WeekDay[];
  badges: ApiBadge[];
};

export type EarnedBadge = { id: string; title: string; description: string };

export type CompleteStepResult = {
  justCompleted: boolean;
  tutorialCompleted: boolean;
  boxCompleted: boolean;
  xpGained: number;
  newBadges: EarnedBadge[];
};

export type BoxRating = { stars: number; comment: string | null };

export type RateBoxResult = BoxRating & { newBadges: EarnedBadge[] };

export const progressApi = {
  rateBox: (boxId: string | number, stars: number, comment: string) =>
    apiRequest<RateBoxResult>(`/v1/app/box-plans/${encodeURIComponent(String(boxId))}/rating`, {
      method: 'PUT',
      body: JSON.stringify({ stars, comment }),
    }),
  me: () => apiRequest<Progress>('/v1/app/me/progress'),
  completeStep: (tutorialId: string, stepId: string) =>
    apiRequest<CompleteStepResult>(
      `/v1/app/tutorials/${encodeURIComponent(tutorialId)}/steps/${encodeURIComponent(stepId)}/complete`,
      { method: 'POST' },
    ),
};
