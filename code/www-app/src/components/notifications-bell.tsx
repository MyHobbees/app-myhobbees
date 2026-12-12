import { useRouter } from 'expo-router';
import { Bell } from 'lucide-react-native';
import { useEffect } from 'react';

import { IconButton } from '@/components/ui/icon-button';
import { useNotificationsStore } from '@/stores/use-notifications-store';

export function NotificationsBell() {
  const router = useRouter();
  const unread = useNotificationsStore((s) => s.unreadCount);
  const refreshUnread = useNotificationsStore((s) => s.refreshUnread);

  useEffect(() => {
    refreshUnread();
  }, [refreshUnread]);

  return <IconButton icon={Bell} label="Notifications" tone="blue" count={unread} onPress={() => router.push('/notifications')} />;
}
