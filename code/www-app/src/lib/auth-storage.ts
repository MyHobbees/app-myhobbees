import { Platform } from 'react-native';
import type { StateStorage } from 'zustand/middleware';

type KeyValueStore = {
  getItem: (key: string) => Promise<string | null> | string | null;
  setItem: (key: string, value: string) => Promise<void> | void;
  removeItem: (key: string) => Promise<void> | void;
};

function webStore(): KeyValueStore {
  return {
    getItem: (key) => {
      try {
        return globalThis.localStorage?.getItem(key) ?? null;
      } catch {
        return null;
      }
    },
    setItem: (key, value) => {
      try {
        globalThis.localStorage?.setItem(key, value);
      } catch {}
    },
    removeItem: (key) => {
      try {
        globalThis.localStorage?.removeItem(key);
      } catch {}
    },
  };
}

function nativeStore(): KeyValueStore {
  const secureStore = () => import('expo-secure-store');
  return {
    getItem: async (key) => (await secureStore()).getItemAsync(key),
    setItem: async (key, value) => (await secureStore()).setItemAsync(key, value),
    removeItem: async (key) => (await secureStore()).deleteItemAsync(key),
  };
}

export function createAuthStorage(): StateStorage {
  let store: KeyValueStore | null = null;
  const resolve = () => (store ??= Platform.OS === 'web' ? webStore() : nativeStore());
  return {
    getItem: (key) => resolve().getItem(key),
    setItem: (key, value) => resolve().setItem(key, value),
    removeItem: (key) => resolve().removeItem(key),
  };
}
