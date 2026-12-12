import { useEffect } from 'react';
import { create } from 'zustand';

import { ApiError } from '@/lib/api';
import { nextBoxErrorMessage } from '@/lib/difficulty';
import { shipmentsApi, type ShipmentsResponse } from '@/lib/shipments';
import { useAuthStore } from '@/stores/use-auth-store';

type ShipmentsState = {
  data: ShipmentsResponse | null;
  status: 'idle' | 'loading' | 'ready' | 'error';
  error: string | null;
  load: () => Promise<void>;
  changeNextBoxLevel: (level: number) => Promise<string | null>;
  reset: () => void;
};

export const useShipmentsStore = create<ShipmentsState>((set, get) => ({
  data: null,
  status: 'idle',
  error: null,
  load: async () => {
    if (get().status === 'loading') return;
    set({ status: 'loading', error: null });
    try {
      const data = await shipmentsApi.get();
      set({ data, status: 'ready' });
    } catch (error) {
      const message = error instanceof ApiError ? error.message : 'Chargement impossible';
      set({ status: 'error', error: message });
    }
  },
  changeNextBoxLevel: async (level) => {
    const refresh = async () => set({ data: await shipmentsApi.get(), status: 'ready', error: null });
    try {
      await shipmentsApi.setNextBoxLevel(level);
    } catch (error) {
      if (error instanceof ApiError && (error.status === 404 || error.status === 409)) {
        await refresh().catch(() => {});
      }
      return nextBoxErrorMessage(error);
    }
    try {
      await refresh();
    } catch {
      return 'Choix enregistré, mais l’affichage n’a pas pu être actualisé.';
    }
    return null;
  },
  reset: () => set({ data: null, status: 'idle', error: null }),
}));

useAuthStore.subscribe((state, previous) => {
  if (previous.token && !state.token) useShipmentsStore.getState().reset();
});

export function useShipments() {
  const state = useShipmentsStore();
  const { status, load } = state;
  useEffect(() => {
    if (status === 'idle') void load();
  }, [status, load]);
  return state;
}
