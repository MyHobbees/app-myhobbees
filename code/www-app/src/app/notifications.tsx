import { Stack, useRouter } from 'expo-router';
import {
  ArrowLeft,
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

import { CText } from '@/components/community/c-text';
import { FilterChip } from '@/components/community/filter-chip';
import { PillButton } from '@/components/community/pill-button';
import { TopBar } from '@/components/community/top-bar';
import { IconButton } from '@/components/community/icon-button';
import { PushOptInCard } from '@/components/push-opt-in';
import { CommunityColors, CommunityRadius } from '@/constants/community-style';
import { useIsDesktop } from '@/hooks/use-is-desktop';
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

const typeStyles: Record<NotificationType, { icon: LucideIcon; tile: string }> = {
  shipment: { icon: Truck, tile: CommunityColors.blue100 },
  forum_like: { icon: Heart, tile: CommunityColors.pink100 },
  forum_reply: { icon: CornerDownLeft, tile: CommunityColors.yellow100 },
  reminder: { icon: Flame, tile: CommunityColors.pink100 },
  badge: { icon: Trophy, tile: CommunityColors.yellow100 },
  rating_reminder: { icon: Star, tile: CommunityColors.yellow100 },
  moderation: { icon: ShieldAlert, tile: CommunityColors.pink100 },
};

type RowProps = {
  item: AppNotification;
  desktop: boolean;
  now: number;
  onOpen: (notification: AppNotification) => void;
};

function NotificationRow({ item, desktop, now, onOpen }: RowProps) {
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
        { backgroundColor: read ? 'transparent' : CommunityColors.white },
      ]}>
      <View
        style={[
          styles.tile,
          { width: tileSize, height: tileSize, backgroundColor: read ? CommunityColors.white : tile },
        ]}>
        <Icon size={20} color={CommunityColors.ink} />
      </View>
      <View style={styles.texts}>
        <CText variant={desktop ? 'body' : 'small'}>
          <CText variant={desktop ? 'bodyStrong' : 'smallStrong'}>{item.title}</CText>
          {item.body !== '' ? ` ${item.body}` : ''}
        </CText>
        <CText variant="caption">
          {desktop ? `${when} · ${categoryLabel(notificationCategory(item.type))}` : when}
        </CText>
      </View>
      {!read && <View accessibilityLabel="Non lue" style={[styles.dot, desktop && styles.dotDesktop]} />}
    </Pressable>
  );
}

export default function NotificationsScreen() {
  const router = useRouter();
  const desktop = useIsDesktop();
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
      return <ActivityIndicator color={CommunityColors.ink} style={styles.state} />;
    }
    if (error) {
      return (
        <View style={styles.state}>
          <CText variant="small" style={styles.centered}>
            {error}
          </CText>
          <PillButton label="Réessayer" variant="secondary" onPress={refresh} />
        </View>
      );
    }
    return (
      <CText variant="small" style={[styles.state, styles.centered]}>
        Aucune notification pour le moment.
      </CText>
    );
  };

  const footer =
    loading && items.length > 0 ? <ActivityIndicator color={CommunityColors.ink} style={styles.footer} /> : null;

  if (desktop) {
    return (
      <View style={styles.page}>
        <Stack.Screen options={{ headerShown: false }} />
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
                <IconButton
                  icon={ArrowLeft}
                  tone="white"
                  label="Retour"
                  onPress={() => (router.canGoBack() ? router.back() : router.replace('/'))}
                />
                <CText variant="h1" style={styles.grow}>
                  Notifications
                </CText>
                <PillButton
                  label="Tout marquer comme lu"
                  variant="outline"
                  disabled={unreadCount === 0}
                  onPress={markAllRead}
                />
              </View>
              <PushOptInCard />
              <View style={styles.chips}>
                {notificationFilters.map((entry) => (
                  <FilterChip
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
    <View style={styles.page}>
      <Stack.Screen options={{ headerShown: false }} />
      <TopBar
        title="Notifications"
        titleSize="h4"
        right={
          unreadCount > 0 ? (
            <Pressable accessibilityRole="button" onPress={markAllRead} hitSlop={8} style={styles.readAll}>
              <CText variant="smallStrong" color={CommunityColors.red700}>
                Tout lire
              </CText>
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
            <CText variant="h5" style={styles.sectionTitle}>
              {section.label}
            </CText>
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
    backgroundColor: CommunityColors.cream,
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
    borderRadius: CommunityRadius.card,
  },
  rowDesktop: {
    gap: 14,
    paddingVertical: 14,
    paddingHorizontal: 16,
    borderRadius: 18,
  },
  tile: {
    borderRadius: CommunityRadius.pill,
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
    borderRadius: CommunityRadius.pill,
    backgroundColor: CommunityColors.red700,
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
