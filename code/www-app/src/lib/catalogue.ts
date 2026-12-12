import { apiRequest } from '@/lib/api';

export type CatalogueStatus = 'not_started' | 'in_progress' | 'completed';

export type CatalogueBoxPlan = {
  id: number;
  theme: string;
  level: number;
  slug: string;
  name: string;
  description: string | null;
  myRating: { stars: number; comment: string | null } | null;
};

export type CatalogueTutorial = {
  id: number;
  boxPlanId: number;
  position: number;
  title: string;
  slug: string;
  description: string | null;
  durationSec: number | null;
  xp: number;
  stepsCount: number;
  status: CatalogueStatus;
};

export type CatalogueResponse = {
  locked: boolean;
  themes: { theme: string }[];
  boxPlans: CatalogueBoxPlan[];
  tutorials: CatalogueTutorial[];
};

export type TutorialStep = {
  id: number;
  position: number;
  title: string;
  description: string | null;
  videoStartSec: number | null;
  completed: boolean;
};

export type TutorialMaterial = { id: number; position: number; label: string };

export type TutorialDetail = {
  id: number;
  boxPlanId: number;
  position: number;
  title: string;
  slug: string;
  description: string | null;
  durationSec: number | null;
  xp: number;
  steps: TutorialStep[];
  materials: TutorialMaterial[];
  progress: {
    status: CatalogueStatus;
    completedStepIds: number[];
    startedAt: string | null;
    completedAt: string | null;
  };
  video: { url: string; expiresAt: string } | null;
};

export const catalogueApi = {
  catalogue: () => apiRequest<CatalogueResponse>('/v1/app/catalogue'),
  tutorial: (id: string | number) => apiRequest<TutorialDetail>(`/v1/app/tutorials/${id}`),
};

export function findBoxPlan(data: CatalogueResponse | null, id: string | number | undefined) {
  return data?.boxPlans.find((b) => String(b.id) === String(id));
}

export function findTutorial(data: CatalogueResponse | null, id: string | number | undefined) {
  return data?.tutorials.find((t) => String(t.id) === String(id));
}

export function tutorialsOfBox(data: CatalogueResponse | null, boxPlanId: number) {
  return (data?.tutorials ?? []).filter((t) => t.boxPlanId === boxPlanId);
}

export function formatDuration(durationSec: number | null): string | null {
  if (!durationSec || durationSec <= 0) return null;
  return `${Math.max(1, Math.round(durationSec / 60))} min`;
}
