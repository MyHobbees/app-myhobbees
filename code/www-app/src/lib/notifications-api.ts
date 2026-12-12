import { apiRequest } from '@/lib/api';

export type NotificationType =
  | 'shipment'
  | 'forum_reply'
  | 'forum_like'
  | 'badge'
  | 'reminder'
  | 'moderation'
  | 'rating_reminder';

export type AppNotification = {
  id: number;
  type: NotificationType;
  title: string;
  body: string;
  link: string | null;
  count: number;
  readAt: string | null;
  createdAt: string;
};

export type NotificationPage = {
  items: AppNotification[];
  nextCursor: string | null;
  unreadCount: number;
};

export type NotificationPreferences = {
  shipment: boolean;
  community: boolean;
  reminders: boolean;
};

export type PreferenceKey = keyof NotificationPreferences;

const BASE = '/v1/app/notifications';
const PREFERENCES = '/v1/app/me/notification-preferences';

export const notificationsApi = {
  list: async (cursor: string | null): Promise<NotificationPage> => {
    const query = cursor ? `?cursor=${encodeURIComponent(cursor)}` : '';
    const page = await apiRequest<NotificationPage>(`${BASE}${query}`);
    return {
      items: page.items ?? [],
      nextCursor: page.nextCursor ?? null,
      unreadCount: page.unreadCount ?? 0,
    };
  },

  markRead: (input: { ids: number[] } | { all: true }) =>
    apiRequest<{ unreadCount: number }>(`${BASE}/read`, { method: 'POST', body: input }),

  getPreferences: () => apiRequest<NotificationPreferences>(PREFERENCES),

  setPreferences: (input: Partial<NotificationPreferences>) =>
    apiRequest<NotificationPreferences>(PREFERENCES, { method: 'PUT', body: input }),
};
