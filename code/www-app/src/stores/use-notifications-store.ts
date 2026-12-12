import { create } from 'zustand';

import {
  notificationsApi,
  type AppNotification,
  type NotificationPreferences,
  type PreferenceKey,
} from '@/lib/notifications-api';
import { useAuthStore } from '@/stores/use-auth-store';

type NotificationsState = {
  items: AppNotification[];
  nextCursor: string | null;
  unreadCount: number;
  loading: boolean;
  loaded: boolean;
  error: string | null;
  preferences: NotificationPreferences | null;
  preferencesError: string | null;
  refresh: () => Promise<void>;
  loadMore: () => Promise<void>;
  refreshUnread: () => Promise<void>;
  markRead: (id: number) => Promise<void>;
  markAllRead: () => Promise<void>;
  loadPreferences: () => Promise<void>;
  setPreference: (key: PreferenceKey, value: boolean) => Promise<void>;
};

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : 'Erreur inconnue';
}

const initial = {
  items: [] as AppNotification[],
  nextCursor: null as string | null,
  unreadCount: 0,
  loading: false,
  loaded: false,
  error: null as string | null,
  preferences: null as NotificationPreferences | null,
  preferencesError: null as string | null,
};

export const useNotificationsStore = create<NotificationsState>((set, get) => ({
  ...initial,

  refresh: async () => {
    if (get().loading) return;
    set({ loading: true, error: null });
    try {
      const page = await notificationsApi.list(null);
      set({
        items: page.items,
        nextCursor: page.nextCursor,
        unreadCount: page.unreadCount,
        loading: false,
        loaded: true,
      });
    } catch (error) {
      set({ loading: false, loaded: true, error: errorMessage(error) });
    }
  },

  loadMore: async () => {
    const { loading, nextCursor } = get();
    if (loading || !nextCursor) return;
    set({ loading: true, error: null });
    try {
      const page = await notificationsApi.list(nextCursor);
      set((state) => {
        const known = new Set(state.items.map((n) => n.id));
        return {
          items: [...state.items, ...page.items.filter((n) => !known.has(n.id))],
          nextCursor: page.nextCursor,
          unreadCount: page.unreadCount,
          loading: false,
        };
      });
    } catch (error) {
      set({ loading: false, error: errorMessage(error) });
    }
  },

  refreshUnread: async () => {
    try {
      const page = await notificationsApi.list(null);
      set({ unreadCount: page.unreadCount });
    } catch {}
  },

  markRead: async (id) => {
    const target = get().items.find((n) => n.id === id);
    if (!target || target.readAt) return;
    set((state) => ({
      items: state.items.map((n) => (n.id === id ? { ...n, readAt: new Date().toISOString() } : n)),
      unreadCount: Math.max(state.unreadCount - 1, 0),
    }));
    try {
      const { unreadCount } = await notificationsApi.markRead({ ids: [id] });
      set({ unreadCount });
    } catch {
      set((state) => ({
        items: state.items.map((n) => (n.id === id ? { ...n, readAt: null } : n)),
        unreadCount: state.unreadCount + 1,
      }));
    }
  },

  markAllRead: async () => {
    const { items, unreadCount } = get();
    if (unreadCount === 0 && items.every((n) => n.readAt)) return;
    const now = new Date().toISOString();
    const unreadIds = new Set(items.filter((n) => !n.readAt).map((n) => n.id));
    set({ items: items.map((n) => (n.readAt ? n : { ...n, readAt: now })), unreadCount: 0 });
    try {
      const result = await notificationsApi.markRead({ all: true });
      set({ unreadCount: result.unreadCount });
    } catch {
      set((state) => ({
        items: state.items.map((n) => (unreadIds.has(n.id) ? { ...n, readAt: null } : n)),
        unreadCount,
      }));
    }
  },

  loadPreferences: async () => {
    try {
      set({ preferences: await notificationsApi.getPreferences(), preferencesError: null });
    } catch (error) {
      set({ preferencesError: errorMessage(error) });
    }
  },

  setPreference: async (key, value) => {
    const previous = get().preferences;
    if (!previous || previous[key] === value) return;
    set({ preferences: { ...previous, [key]: value }, preferencesError: null });
    try {
      set({ preferences: await notificationsApi.setPreferences({ [key]: value }) });
    } catch (error) {
      set((state) => ({
        preferences: state.preferences ? { ...state.preferences, [key]: previous[key] } : previous,
        preferencesError: errorMessage(error),
      }));
    }
  },
}));

useAuthStore.subscribe((state, previous) => {
  if (previous.token && !state.token) useNotificationsStore.setState(initial);
});
