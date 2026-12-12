import { useRouter } from 'expo-router';
import { Award, Flame, Heart, MessageCircle, Package, ShieldAlert, Star } from 'lucide-react-native';
import { useEffect } from 'react';
import { ActivityIndicator, FlatList, Linking, Pressable, StyleSheet, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { MaxContentWidth, Radius, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { type AppNotification, type NotificationType } from '@/lib/notifications-api';
import { timeAgo } from '@/lib/utils';
import { useNotificationsStore } from '@/stores/use-notifications-store';

const typeIcons: Record<NotificationType, typeof Package> = {
  shipment: Package,
  forum_reply: MessageCircle,
  forum_like: Heart,
  badge: Award,
  reminder: Flame,
  rating_reminder: Star,
  moderation: ShieldAlert,
};

export default function NotificationsScreen() {
  const theme = useTheme();
  const router = useRouter();
  const items = useNotificationsStore((s) => s.items);
  const loading = useNotificationsStore((s) => s.loading);
  const loaded = useNotificationsStore((s) => s.loaded);
  const error = useNotificationsStore((s) => s.error);
  const unreadCount = useNotificationsStore((s) => s.unreadCount);
  const refresh = useNotificationsStore((s) => s.refresh);
  const loadMore = useNotificationsStore((s) => s.loadMore);
  const markRead = useNotificationsStore((s) => s.markRead);
  const markAllRead = useNotificationsStore((s) => s.markAllRead);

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

  const renderEmpty = () => {
    if (!loaded || (loading && items.length === 0)) {
      return <ActivityIndicator color={theme.brand} style={styles.state} />;
    }
    if (error) {
      return (
        <View style={styles.state}>
          <ThemedText type="small" themeColor="textSecondary" style={styles.centered}>
            {error}
          </ThemedText>
          <Pressable onPress={refresh} hitSlop={8}>
            <ThemedText type="smallBold" style={{ color: theme.brand }}>
              Réessayer
            </ThemedText>
          </Pressable>
        </View>
      );
    }
    return (
      <ThemedText type="small" themeColor="textSecondary" style={[styles.state, styles.centered]}>
        Aucune notification pour le moment.
      </ThemedText>
    );
  };

  return (
    <FlatList
      style={{ backgroundColor: theme.background }}
      contentContainerStyle={styles.scroll}
      data={items}
      keyExtractor={(n) => String(n.id)}
      refreshing={loading && items.length > 0}
      onRefresh={refresh}
      onEndReached={loadMore}
      onEndReachedThreshold={0.4}
      ListHeaderComponent={
        items.length > 0 ? (
          <Pressable
            onPress={markAllRead}
            disabled={unreadCount === 0}
            hitSlop={8}
            style={[styles.markAll, unreadCount === 0 && styles.pressed]}>
            <ThemedText type="small" style={{ color: theme.brand }}>
              Tout marquer comme lu
            </ThemedText>
          </Pressable>
        ) : null
      }
      ListEmptyComponent={renderEmpty}
      ListFooterComponent={
        loading && items.length > 0 ? <ActivityIndicator color={theme.brand} style={styles.footer} /> : null
      }
      ItemSeparatorComponent={() => <View style={styles.separator} />}
      renderItem={({ item }) => {
        const Icon = typeIcons[item.type] ?? Package;
        const read = item.readAt !== null;
        return (
          <Pressable
            onPress={() => open(item)}
            style={({ pressed }) => [
              styles.row,
              { backgroundColor: read ? theme.backgroundElement : theme.brandSoft },
              pressed && styles.pressed,
            ]}>
            <Icon size={20} color={read ? theme.textSecondary : theme.brand} style={styles.rowIcon} />
            <View style={styles.texts}>
              <ThemedText type="smallBold">{item.title}</ThemedText>
              {item.body !== '' && (
                <ThemedText type="small" themeColor="textSecondary" numberOfLines={2}>
                  {item.body}
                </ThemedText>
              )}
              <ThemedText type="small" themeColor="textSecondary" style={styles.time}>
                {timeAgo(item.createdAt)}
              </ThemedText>
            </View>
            {!read && <View style={[styles.dot, { backgroundColor: theme.brand }]} />}
          </Pressable>
        );
      }}
    />
  );
}

const styles = StyleSheet.create({
  scroll: {
    padding: Spacing.three,
    width: '100%',
    maxWidth: MaxContentWidth,
    alignSelf: 'center',
  },
  separator: {
    height: Spacing.two,
  },
  markAll: {
    alignSelf: 'flex-end',
    marginBottom: Spacing.two,
  },
  state: {
    marginTop: Spacing.five,
    alignItems: 'center',
    gap: Spacing.two,
  },
  centered: {
    textAlign: 'center',
  },
  footer: {
    marginTop: Spacing.three,
  },
  row: {
    flexDirection: 'row',
    gap: Spacing.three,
    borderRadius: Radius.lg,
    padding: Spacing.three,
    alignItems: 'flex-start',
  },
  pressed: {
    opacity: 0.6,
  },
  rowIcon: {
    marginTop: 2,
  },
  texts: {
    flex: 1,
    gap: 2,
  },
  time: {
    fontSize: 12,
  },
  dot: {
    width: 10,
    height: 10,
    borderRadius: Radius.full,
    marginTop: 6,
  },
});
