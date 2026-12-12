import { useAuthStore } from '@/stores/use-auth-store';

jest.mock('react-native', () => ({ Platform: { OS: 'web' } }));

const user = { id: 1, email: 'a@b.fr', displayName: null, username: null, avatarKey: null };

class MemoryStorage {
  data = new Map<string, string>();
  getItem(k: string) {
    return this.data.get(k) ?? null;
  }
  setItem(k: string, v: string) {
    this.data.set(k, v);
  }
  removeItem(k: string) {
    this.data.delete(k);
  }
}

describe('auth store persistence', () => {
  const storage = new MemoryStorage();

  beforeAll(() => {
    (globalThis as unknown as { localStorage: MemoryStorage }).localStorage = storage;
  });

  it('persists the token on login and clears it on logout', () => {
    useAuthStore.getState().login('tok', user);
    const saved = JSON.parse(storage.getItem('app-auth') as string);
    expect(saved).toEqual({ state: { token: 'tok', user }, version: 1 });

    useAuthStore.getState().logout();
    expect(JSON.parse(storage.getItem('app-auth') as string).state).toEqual({ token: null, user: null });
  });

  it('restores a session after reload and drops pre-versioned data', async () => {
    storage.setItem('app-auth', JSON.stringify({ state: { token: 'tok', user }, version: 1 }));
    await useAuthStore.persist.rehydrate();
    expect(useAuthStore.getState().token).toBe('tok');

    storage.setItem('app-auth', JSON.stringify({ state: { token: 'legacy', user }, version: 0 }));
    await useAuthStore.persist.rehydrate();
    expect(useAuthStore.getState().token).toBeNull();
  });
});
