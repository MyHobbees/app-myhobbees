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
    (set) => ({
      token: null,
      user: null,
      login: (token, user) => set({ token, user }),
      logout: () => set({ token: null, user: null }),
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
