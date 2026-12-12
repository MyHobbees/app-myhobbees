import { Stack, useRouter } from 'expo-router';
import {
  CornerDownLeft,
  Flame,
  Heart,
  ShieldAlert,
  Star,
  Trophy,
  Truck,
  type LucideIcon,
} from 'lucide-react-native';
import { useEffect, useMemo, useState } from 'react';
import { ActivityIndicator, FlatList, Linking, Platform, Pressable, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { ThemedText } from '@/components/themed-text';
import { Chip } from '@/components/ui/chip';
import { AppButton } from '@/components/ui/app-button';
import { TopBar } from '@/components/ui/top-bar';
import { DesktopNav } from '@/components/desktop-top-bar';
import { PushOptInCard } from '@/components/push-opt-in';
import { Radius } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { useTheme } from '@/hooks/use-theme';
import {
  categoryLabel,
  filterNotifications,
  groupNotifications,
  notificationCategory,
  notificationFilters,
  whenLabel,
  type NotificationFilter,
} from '@/lib/community';
import { type AppNotification, type NotificationType } from '@/lib/notifications-api';
import { useNotificationsStore } from '@/stores/use-notifications-store';

type TileTone = 'surfaceBlue' | 'surfacePink' | 'surfaceYellow';

const typeStyles: Record<NotificationType, { icon: LucideIcon; tile: TileTone }> = {
  shipment: { icon: Truck, tile: 'surfaceBlue' },
  forum_like: { icon: Heart, tile: 'surfacePink' },
  forum_reply: { icon: CornerDownLeft, tile: 'surfaceYellow' },
  reminder: { icon: Flame, tile: 'surfacePink' },
  badge: { icon: Trophy, tile: 'surfaceYellow' },
  rating_reminder: { icon: Star, tile: 'surfaceYellow' },
  moderation: { icon: ShieldAlert, tile: 'surfacePink' },
};

type RowProps = {
  item: AppNotification;
  desktop: boolean;
  now: number;
  onOpen: (notification: AppNotification) => void;
};

function NotificationRow({ item, desktop, now, onOpen }: RowProps) {
  const theme = useTheme();
  const { icon: Icon, tile } = typeStyles[item.type] ?? typeStyles.shipment;
  const read = item.readAt !== null;
  const tileSize = desktop ? 44 : 40;
  const when = whenLabel(item.createdAt, now);

  return (
    <Pressable
      accessibilityRole="button"
      onPress={() => onOpen(item)}
      style={[
        styles.row,
        desktop && styles.rowDesktop,
        { backgroundColor: read ? 'transparent' : theme.backgroundElement },
      ]}>
      <View
        style={[
          styles.tile,
          { width: tileSize, height: tileSize, backgroundColor: read ? theme.backgroundElement : theme[tile] },
        ]}>
        <Icon size={20} color={theme.text} />
      </View>
      <View style={styles.texts}>
        <ThemedText type={desktop ? 'default' : 'small'}>
          <ThemedText type={desktop ? 'defaultBold' : 'smallBold'}>{item.title}</ThemedText>
          {item.body !== '' ? ` ${item.body}` : ''}
        </ThemedText>
        <ThemedText type="caption">
          {desktop ? `${when} · ${categoryLabel(notificationCategory(item.type))}` : when}
        </ThemedText>
      </View>
      {!read && <View accessibilityLabel="Non lue" style={[styles.dot, desktop && styles.dotDesktop, { backgroundColor: theme.brandDeep }]} />}
    </Pressable>
  );
}

export default function NotificationsScreen() {
  const router = useRouter();
  const desktop = useIsDesktop();
  const theme = useTheme();
  const insets = useSafeAreaInsets();
  const items = useNotificationsStore((s) => s.items);
  const loading = useNotificationsStore((s) => s.loading);
  const loaded = useNotificationsStore((s) => s.loaded);
  const error = useNotificationsStore((s) => s.error);
  const unreadCount = useNotificationsStore((s) => s.unreadCount);
  const refresh = useNotificationsStore((s) => s.refresh);
  const loadMore = useNotificationsStore((s) => s.loadMore);
  const markRead = useNotificationsStore((s) => s.markRead);
  const markAllRead = useNotificationsStore((s) => s.markAllRead);
  const [filter, setFilter] = useState<NotificationFilter>('all');
  const [now] = useState(() => Date.now());

  useEffect(() => {
    refresh();
  }, [refresh]);

  const open = async (notification: AppNotification) => {
    await markRead(notification.id);
    const { link } = notification;
    if (!link) return;
    if (link.startsWith('/') && !link.startsWith('//')) router.push(link as never);
    else if (/^https?:\/\//.test(link)) Linking.openURL(link).catch(() => {});
  };

  const visible = useMemo(() => filterNotifications(items, desktop ? filter : 'all'), [items, filter, desktop]);
  const sections = useMemo(() => groupNotifications(visible, now), [visible, now]);

  const renderEmpty = () => {
    if (!loaded || (loading && items.length === 0)) {
      return <ActivityIndicator color={theme.text} style={styles.state} />;
    }
    if (error) {
      return (
        <View style={styles.state}>
          <ThemedText type="small" style={styles.centered}>
            {error}
          </ThemedText>
          <AppButton label="Réessayer" variant="secondary" onPress={refresh} />
        </View>
      );
    }
    return (
      <ThemedText type="small" style={[styles.state, styles.centered]}>
        Aucune notification pour le moment.
      </ThemedText>
    );
  };

  const footer =
    loading && items.length > 0 ? <ActivityIndicator color={theme.text} style={styles.footer} /> : null;

  if (desktop) {
    return (
      <View style={[styles.page, { backgroundColor: theme.background }]}>
        <Stack.Screen options={{ headerShown: false }} />
        <DesktopNav />
        <FlatList
          data={visible}
          keyExtractor={(n) => String(n.id)}
          contentContainerStyle={styles.desktopScroll}
          refreshing={loading && items.length > 0}
          onRefresh={refresh}
          onEndReached={loadMore}
          onEndReachedThreshold={0.4}
          ListHeaderComponent={
            <View style={styles.desktopHeader}>
              <View style={styles.titleRow}>
                <ThemedText type="title" style={styles.grow}>
                  Notifications
                </ThemedText>
                <AppButton
                  label="Tout marquer comme lu"
                  variant="outline"
                  disabled={unreadCount === 0}
                  onPress={markAllRead}
                />
              </View>
              <PushOptInCard />
              <View style={styles.chips}>
                {notificationFilters.map((entry) => (
                  <Chip
                    key={entry.id}
                    label={entry.label}
                    selected={filter === entry.id}
                    onPress={() => setFilter(entry.id)}
                  />
                ))}
              </View>
            </View>
          }
          ItemSeparatorComponent={() => <View style={styles.separatorDesktop} />}
          ListEmptyComponent={renderEmpty}
          ListFooterComponent={footer}
          renderItem={({ item }) => <NotificationRow item={item} desktop now={now} onOpen={open} />}
        />
      </View>
    );
  }

  return (
    <View style={[styles.page, { backgroundColor: theme.background }]}>
      <Stack.Screen options={{ headerShown: false }} />
      <TopBar
        title="Notifications"
        titleSize="h4"
        right={
          unreadCount > 0 ? (
            <Pressable accessibilityRole="button" onPress={markAllRead} hitSlop={8} style={styles.readAll}>
              <ThemedText type="smallBold" color={theme.brandDeep}>
                Tout lire
              </ThemedText>
            </Pressable>
          ) : null
        }
      />
      <FlatList
        data={sections}
        keyExtractor={(section) => section.key}
        contentContainerStyle={[styles.mobileScroll, { paddingBottom: Platform.OS === 'web' ? 24 : insets.bottom + 24 }]}
        refreshing={loading && items.length > 0}
        onRefresh={refresh}
        onEndReached={loadMore}
        onEndReachedThreshold={0.4}
        ListEmptyComponent={renderEmpty}
        ListFooterComponent={footer}
        renderItem={({ item: section }) => (
          <View style={styles.section}>
            <ThemedText type="h5" style={styles.sectionTitle}>
              {section.label}
            </ThemedText>
            {section.items.map((entry) => (
              <NotificationRow key={entry.id} item={entry} desktop={false} now={now} onOpen={open} />
            ))}
          </View>
        )}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  page: {
    flex: 1,
  },
  grow: {
    flex: 1,
  },
  readAll: {
    paddingHorizontal: 8,
    height: 40,
    justifyContent: 'center',
  },
  mobileScroll: {
    paddingHorizontal: 16,
    gap: 16,
  },
  section: {
    gap: 4,
  },
  sectionTitle: {
    marginLeft: 4,
    marginBottom: 4,
  },
  desktopScroll: {
    width: '100%',
    maxWidth: 800,
    alignSelf: 'center',
    paddingHorizontal: 24,
    paddingTop: 40,
    paddingBottom: 64,
  },
  desktopHeader: {
    gap: 20,
    marginBottom: 20,
  },
  titleRow: {
    flexDirection: 'row',
    alignItems: 'flex-end',
    gap: 12,
  },
  chips: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 8,
  },
  separatorDesktop: {
    height: 6,
  },
  row: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: 12,
    padding: 12,
    borderRadius: Radius.card,
  },
  rowDesktop: {
    gap: 14,
    paddingVertical: 14,
    paddingHorizontal: 16,
    borderRadius: 18,
  },
  tile: {
    borderRadius: Radius.full,
    alignItems: 'center',
    justifyContent: 'center',
  },
  texts: {
    flex: 1,
    gap: 2,
  },
  dot: {
    width: 10,
    height: 10,
    borderRadius: Radius.full,
    marginTop: 6,
  },
  dotDesktop: {
    marginTop: 8,
  },
  state: {
    marginTop: 32,
    alignItems: 'center',
    gap: 12,
  },
  centered: {
    textAlign: 'center',
  },
  footer: {
    marginTop: 16,
  },
});
