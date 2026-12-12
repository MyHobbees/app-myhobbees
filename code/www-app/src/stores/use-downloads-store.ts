import { create } from 'zustand';

import {
  clearOfflineTutorials,
  deleteOfflineTutorial,
  listOfflineTutorials,
  offlineSupported,
  type OfflineTutorial,
} from '@/lib/offline-db';
import { DownloadCancelled, downloadTutorial, revalidateOfflineTutorials } from '@/lib/offline-downloads';
import { useAuthStore } from '@/stores/use-auth-store';

type DownloadsState = {
  supported: boolean;
  records: OfflineTutorial[];
  active: Record<string, number>;
  failures: Record<string, string>;
  load: () => Promise<void>;
  start: (id: string) => Promise<void>;
  cancel: (id: string) => void;
  remove: (id: string) => Promise<void>;
  revalidate: () => Promise<void>;
  wipe: () => Promise<void>;
};

const controllers = new Map<string, AbortController>();

export const useDownloadsStore = create<DownloadsState>((set, get) => ({
  supported: offlineSupported(),
  records: [],
  active: {},
  failures: {},

  load: async () => {
    if (!get().supported) return;
    try {
      set({ records: await listOfflineTutorials() });
    } catch {}
  },

  start: async (id) => {
    if (!get().supported || controllers.has(id)) return;
    const controller = new AbortController();
    controllers.set(id, controller);
    set((state) => ({
      active: { ...state.active, [id]: 0 },
      failures: { ...state.failures, [id]: '' },
    }));
    try {
      await downloadTutorial(id, controller.signal, (progress) =>
        set((state) => ({ active: { ...state.active, [id]: progress } })),
      );
      await get().load();
    } catch (error) {
      if (!(error instanceof DownloadCancelled)) {
        const message = error instanceof Error ? error.message : 'Téléchargement impossible';
        set((state) => ({ failures: { ...state.failures, [id]: message } }));
      }
    } finally {
      controllers.delete(id);
      set((state) => {
        const { [id]: _done, ...rest } = state.active;
        return { active: rest };
      });
    }
  },

  cancel: (id) => controllers.get(id)?.abort(),

  remove: async (id) => {
    await deleteOfflineTutorial(id);
    await get().load();
  },

  revalidate: async () => {
    if (!get().supported) return;
    try {
      await revalidateOfflineTutorials();
    } catch {}
    await get().load();
  },

  wipe: async () => {
    controllers.forEach((controller) => controller.abort());
    set({ records: [], active: {}, failures: {} });
    if (!get().supported) return;
    try {
      await clearOfflineTutorials();
    } catch {}
  },
}));

export function isDownloaded(records: OfflineTutorial[], id: string | number) {
  return records.some((record) => record.id === String(id));
}

useAuthStore.subscribe((state, previous) => {
  if (previous.token && !state.token) void useDownloadsStore.getState().wipe();
});
