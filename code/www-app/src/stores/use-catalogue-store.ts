import { useEffect } from 'react';
import { create } from 'zustand';

import { ApiError } from '@/lib/api';
import { catalogueApi, type CatalogueResponse } from '@/lib/catalogue';
import { useAuthStore } from '@/stores/use-auth-store';

type CatalogueState = {
  data: CatalogueResponse | null;
  status: 'idle' | 'loading' | 'ready' | 'error';
  error: string | null;
  load: () => Promise<void>;
  reset: () => void;
};

export const useCatalogueStore = create<CatalogueState>((set, get) => ({
  data: null,
  status: 'idle',
  error: null,
  load: async () => {
    if (get().status === 'loading') return;
    set({ status: 'loading', error: null });
    try {
      const data = await catalogueApi.catalogue();
      set({ data, status: 'ready' });
    } catch (error) {
      const message = error instanceof ApiError ? error.message : 'Chargement impossible';
      set({ status: 'error', error: message });
    }
  },
  reset: () => set({ data: null, status: 'idle', error: null }),
}));

useAuthStore.subscribe((state, previous) => {
  if (previous.token && !state.token) useCatalogueStore.getState().reset();
});

export function useCatalogue() {
  const state = useCatalogueStore();
  const { status, load } = state;
  useEffect(() => {
    if (status === 'idle') void load();
  }, [status, load]);
  return state;
}
