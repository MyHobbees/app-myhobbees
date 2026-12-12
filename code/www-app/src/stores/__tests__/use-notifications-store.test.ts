import { notificationsApi, type AppNotification } from '@/lib/notifications-api';
import { useNotificationsStore } from '@/stores/use-notifications-store';

jest.mock('react-native', () => ({ Platform: { OS: 'web' } }));
jest.mock('@/lib/notifications-api', () => ({
  notificationsApi: {
    list: jest.fn(),
    markRead: jest.fn(),
    getPreferences: jest.fn(),
    setPreferences: jest.fn(),
  },
}));

const api = notificationsApi as jest.Mocked<typeof notificationsApi>;

function notification(id: number, overrides: Partial<AppNotification> = {}): AppNotification {
  return {
    id,
    type: 'forum_reply',
    title: `n${id}`,
    body: '',
    link: null,
    count: 1,
    readAt: null,
    createdAt: '2026-01-01T00:00:00Z',
    ...overrides,
  };
}

beforeEach(() => {
  jest.resetAllMocks();
  useNotificationsStore.setState({
    items: [],
    nextCursor: null,
    unreadCount: 0,
    loading: false,
    loaded: false,
    error: null,
    preferences: null,
    preferencesError: null,
  });
});

describe('listing', () => {
  it('loads the first page with the unread count', async () => {
    api.list.mockResolvedValue({ items: [notification(2), notification(1)], nextCursor: 'c1', unreadCount: 2 });
    await useNotificationsStore.getState().refresh();
    expect(api.list).toHaveBeenCalledWith(null);
    expect(useNotificationsStore.getState()).toMatchObject({
      unreadCount: 2,
      nextCursor: 'c1',
      loaded: true,
      loading: false,
    });
  });

  it('appends the next page behind the cursor without duplicates', async () => {
    api.list
      .mockResolvedValueOnce({ items: [notification(2), notification(1)], nextCursor: 'c1', unreadCount: 2 })
      .mockResolvedValueOnce({ items: [notification(1), notification(0)], nextCursor: null, unreadCount: 2 });
    await useNotificationsStore.getState().refresh();
    await useNotificationsStore.getState().loadMore();
    expect(api.list).toHaveBeenLastCalledWith('c1');
    expect(useNotificationsStore.getState().items.map((n) => n.id)).toEqual([2, 1, 0]);
    expect(useNotificationsStore.getState().nextCursor).toBeNull();
  });

  it('does not load more without a cursor', async () => {
    await useNotificationsStore.getState().loadMore();
    expect(api.list).not.toHaveBeenCalled();
  });

  it('keeps the error message when loading fails', async () => {
    api.list.mockRejectedValue(new Error('boom'));
    await useNotificationsStore.getState().refresh();
    expect(useNotificationsStore.getState()).toMatchObject({ error: 'boom', loaded: true, loading: false });
  });

  it('refreshUnread only updates the counter', async () => {
    useNotificationsStore.setState({ items: [notification(1)] });
    api.list.mockResolvedValue({ items: [], nextCursor: null, unreadCount: 4 });
    await useNotificationsStore.getState().refreshUnread();
    expect(useNotificationsStore.getState().unreadCount).toBe(4);
    expect(useNotificationsStore.getState().items).toHaveLength(1);
  });
});

describe('reading', () => {
  beforeEach(() => {
    useNotificationsStore.setState({ items: [notification(1), notification(2)], unreadCount: 2 });
  });

  it('marks one notification read immediately then settles on the server count', async () => {
    api.markRead.mockResolvedValue({ unreadCount: 1 });
    const pending = useNotificationsStore.getState().markRead(1);
    expect(useNotificationsStore.getState().items[0].readAt).not.toBeNull();
    expect(useNotificationsStore.getState().unreadCount).toBe(1);
    await pending;
    expect(api.markRead).toHaveBeenCalledWith({ ids: [1] });
  });

  it('rolls back when marking one read fails', async () => {
    api.markRead.mockRejectedValue(new Error('500'));
    await useNotificationsStore.getState().markRead(1);
    expect(useNotificationsStore.getState().items[0].readAt).toBeNull();
    expect(useNotificationsStore.getState().unreadCount).toBe(2);
  });

  it('ignores an already read notification', async () => {
    useNotificationsStore.setState({ items: [notification(1, { readAt: '2026-01-02T00:00:00Z' })], unreadCount: 0 });
    await useNotificationsStore.getState().markRead(1);
    expect(api.markRead).not.toHaveBeenCalled();
  });

  it('marks everything read optimistically', async () => {
    api.markRead.mockResolvedValue({ unreadCount: 0 });
    const pending = useNotificationsStore.getState().markAllRead();
    expect(useNotificationsStore.getState().unreadCount).toBe(0);
    expect(useNotificationsStore.getState().items.every((n) => n.readAt)).toBe(true);
    await pending;
    expect(api.markRead).toHaveBeenCalledWith({ all: true });
  });

  it('rolls back mark-all-read on failure', async () => {
    useNotificationsStore.setState({
      items: [notification(1), notification(2, { readAt: '2026-01-02T00:00:00Z' })],
      unreadCount: 1,
    });
    api.markRead.mockRejectedValue(new Error('500'));
    await useNotificationsStore.getState().markAllRead();
    const { items, unreadCount } = useNotificationsStore.getState();
    expect(items[0].readAt).toBeNull();
    expect(items[1].readAt).toBe('2026-01-02T00:00:00Z');
    expect(unreadCount).toBe(1);
  });
});

describe('preferences', () => {
  const all = { shipment: true, community: true, reminders: true };

  it('loads the preferences', async () => {
    api.getPreferences.mockResolvedValue(all);
    await useNotificationsStore.getState().loadPreferences();
    expect(useNotificationsStore.getState().preferences).toEqual(all);
  });

  it('toggles optimistically then keeps the server answer', async () => {
    useNotificationsStore.setState({ preferences: all });
    api.setPreferences.mockResolvedValue({ ...all, community: false });
    const pending = useNotificationsStore.getState().setPreference('community', false);
    expect(useNotificationsStore.getState().preferences?.community).toBe(false);
    await pending;
    expect(api.setPreferences).toHaveBeenCalledWith({ community: false });
    expect(useNotificationsStore.getState().preferences).toEqual({ ...all, community: false });
  });

  it('rolls the toggle back when the call fails', async () => {
    useNotificationsStore.setState({ preferences: all });
    api.setPreferences.mockRejectedValue(new Error('500'));
    await useNotificationsStore.getState().setPreference('shipment', false);
    expect(useNotificationsStore.getState().preferences).toEqual(all);
    expect(useNotificationsStore.getState().preferencesError).toBe('500');
  });
});
