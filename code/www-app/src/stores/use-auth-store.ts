import { useSyncExternalStore } from 'react';
import { create } from 'zustand';
import { createJSONStorage, persist } from 'zustand/middleware';

import { createAuthStorage } from '@/lib/auth-storage';

export type AuthUser = {
  id: number;
  email: string;
  displayName: string | null;
  username: string | null;
  avatarKey: string | null;
};

type AuthState = {
  token: string | null;
  user: AuthUser | null;
  login: (token: string, user: AuthUser) => void;
  logout: () => void;
};

export const useAuthStore = create<AuthState>()(
  persist(
    (set, get) => ({
      token: null,
      user: null,
      login: (token, user) => set({ token, user }),
      logout: () => {
        const { token } = get();
        if (token) void import('@/lib/web-push').then((m) => m.detachPush(token)).catch(() => {});
        set({ token: null, user: null });
      },
    }),
    {
      name: 'app-auth',
      version: 1,
      storage: createJSONStorage(createAuthStorage),
      partialize: (state) => ({ token: state.token, user: state.user }),
      migrate: (persistedState, version) =>
        version < 1 ? { token: null, user: null } : (persistedState as AuthState),
    },
  ),
);

export function useAuthHydrated() {
  return useSyncExternalStore(
    (onChange) => useAuthStore.persist.onFinishHydration(onChange),
    () => useAuthStore.persist.hasHydrated(),
    () => false,
  );
}
