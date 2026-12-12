import { useRouter } from 'expo-router';
import { Plus } from 'lucide-react-native';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { ActivityIndicator, FlatList, Platform, Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { TopicDetail } from '@/app/community/topic/[id]';
import { ThemedText } from '@/components/themed-text';
import { Chip } from '@/components/ui/chip';
import { AppButton } from '@/components/ui/app-button';
import { NotificationsBell } from '@/components/notifications-bell';
import { TopicCard } from '@/components/topic-card';
import { BottomTabInset, Radius } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { useTheme } from '@/hooks/use-theme';
import { tagLabel } from '@/lib/community';
import { DESKTOP_MAX_WIDTH } from '@/lib/layout';
import { emptyFeed, feedKey, useForumStore, type FeedParams } from '@/stores/use-forum-store';

type Tab = 'recent' | 'popular' | 'mine';

const tabs: { id: Tab; label: string }[] = [
  { id: 'recent', label: 'Récents' },
  { id: 'popular', label: 'Populaires' },
  { id: 'mine', label: 'Mes sujets' },
];

export default function CommunityScreen() {
  const router = useRouter();
  const insets = useSafeAreaInsets();
  const desktop = useIsDesktop();
  const theme = useTheme();
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const [tab, setTab] = useState<Tab>('recent');
  const [tag, setTag] = useState<number | null>(null);

  const params = useMemo<FeedParams>(
    () => ({ sort: tab === 'popular' ? 'popular' : 'recent', tag, mine: tab === 'mine' }),
    [tab, tag],
  );
  const key = feedKey(params);
  const feed = useForumStore((s) => s.feeds[key] ?? emptyFeed);
  const topics = useForumStore((s) => s.topics);
  const boxTags = useForumStore((s) => s.boxTags);
  const loadFeed = useForumStore((s) => s.loadFeed);
  const loadMore = useForumStore((s) => s.loadMore);
  const loadBoxTags = useForumStore((s) => s.loadBoxTags);

  useEffect(() => {
    loadBoxTags();
  }, [loadBoxTags]);

  useEffect(() => {
    if (!feed.loaded && !feed.loading) loadFeed(params);
  }, [feed.loaded, feed.loading, loadFeed, params]);

  const onEndReached = useCallback(() => {
    loadMore(params);
  }, [loadMore, params]);

  const items = feed.ids.map((id) => topics[id]).filter(Boolean);
  const activeId = selectedId ?? items[0]?.id ?? null;
  const openNew = () => router.push('/community/new');

  const tagChips = (
    <>
      <Chip label="Tous" selected={tag === null} onPress={() => setTag(null)} />
      {boxTags.map((box) => (
        <Chip
          key={box.id}
          label={tagLabel(box.name)}
          selected={tag === box.id}
          onPress={() => setTag(tag === box.id ? null : box.id)}
        />
      ))}
    </>
  );

  const tabsRow = (
    <View style={styles.tabs} accessibilityRole="tablist">
      {tabs.map((t) => (
        <Pressable
          key={t.id}
          accessibilityRole="tab"
          accessibilityState={{ selected: tab === t.id }}
          onPress={() => setTab(t.id)}
          style={[styles.tab, tab === t.id && { borderBottomColor: theme.text }]}>
          <ThemedText type={tab === t.id ? 'smallBold' : 'small'}>{t.label}</ThemedText>
        </Pressable>
      ))}
    </View>
  );

  const mobileHeader = (
    <View>
      <View
        style={[
          styles.mobileHeader,
          { backgroundColor: theme.background, paddingTop: Platform.OS === 'web' ? 24 : insets.top + 12 },
        ]}>
        <View style={styles.titleRow}>
          <View style={styles.grow}>
            <ThemedText type="h4">La ruche</ThemedText>
            <ThemedText type="small">Partage tes créations, pose tes questions !</ThemedText>
          </View>
          <NotificationsBell />
        </View>
        <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.chipRow}>
          {tagChips}
        </ScrollView>
      </View>
      <View style={styles.mobileTabs}>{tabsRow}</View>
    </View>
  );

  const emptyState = feed.loading ? null : feed.error ? (
    <View style={styles.state}>
      <ThemedText type="small">{feed.error}</ThemedText>
      <AppButton label="Réessayer" variant="secondary" onPress={() => loadFeed(params)} />
    </View>
  ) : (
    <View style={styles.state}>
      <ThemedText type="small">Aucun sujet pour le moment.</ThemedText>
    </View>
  );

  const footer = feed.loading ? (
    <View style={styles.state}>
      <ActivityIndicator color={theme.text} />
    </View>
  ) : null;

  if (!desktop) {
    const fabBottom = (Platform.OS === 'ios' ? 16 : Math.max(BottomTabInset, 84) + 16) + (Platform.OS === 'ios' ? 0 : insets.bottom);
    return (
      <View style={[styles.mobileRoot, { backgroundColor: theme.surfaceBlue }]}>
        <FlatList
          data={items}
          keyExtractor={(topic) => String(topic.id)}
          contentContainerStyle={{ paddingBottom: fabBottom + 72 }}
          ListHeaderComponent={mobileHeader}
          renderItem={({ item }) => (
            <View style={styles.mobileItem}>
              <TopicCard topic={item} />
            </View>
          )}
          ListEmptyComponent={emptyState}
          ListFooterComponent={footer}
          onEndReached={onEndReached}
          onEndReachedThreshold={0.5}
          refreshing={feed.loading && feed.ids.length === 0}
          onRefresh={() => loadFeed(params)}
        />
        <AppButton
          label="Nouveau sujet"
          icon={Plus}
          onPress={openNew}
          size="xl"
          style={[styles.fab, { bottom: fabBottom }]}
        />
      </View>
    );
  }

  return (
    <View style={[styles.desktopRoot, { backgroundColor: theme.surfaceBlue }]}>
      <View style={styles.desktopInner}>
        <View style={styles.desktopTitleRow}>
          <View style={styles.grow}>
            <ThemedText type="title">La ruche</ThemedText>
            <ThemedText type="default">Partage tes créations, pose tes questions et encourage les autres !</ThemedText>
          </View>
          <AppButton label="Nouveau sujet" icon={Plus} onPress={openNew} size="lg" />
        </View>

        <View style={styles.desktopChips}>
          {tagChips}
          <ThemedText type="caption" style={styles.chipNote}>
            Les tags sont ajoutés automatiquement selon la box réalisée.
          </ThemedText>
        </View>

        <View style={styles.split}>
          <View style={styles.listPane}>
            {tabsRow}
            <FlatList
              data={items}
              keyExtractor={(topic) => String(topic.id)}
              contentContainerStyle={styles.desktopList}
              renderItem={({ item }) => (
                <TopicCard topic={item} onSelect={setSelectedId} selected={item.id === activeId} />
              )}
              ListEmptyComponent={emptyState}
              ListFooterComponent={footer}
              onEndReached={onEndReached}
              onEndReachedThreshold={0.5}
            />
          </View>
          <View style={[styles.detailPane, { backgroundColor: theme.backgroundElement }]}>
            {activeId !== null ? (
              <TopicDetail key={activeId} id={activeId} embedded />
            ) : (
              <View style={styles.placeholder}>
                <ThemedText type="small">Sélectionne un sujet pour le lire.</ThemedText>
              </View>
            )}
          </View>
        </View>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  grow: {
    flex: 1,
  },
  mobileRoot: {
    flex: 1,
  },
  mobileHeader: {
    paddingHorizontal: 20,
    paddingBottom: 14,
    gap: 12,
  },
  titleRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
  },
  chipRow: {
    gap: 8,
  },
  mobileTabs: {
    paddingHorizontal: 20,
    paddingTop: 14,
    paddingBottom: 12,
  },
  mobileItem: {
    paddingHorizontal: 16,
    paddingBottom: 12,
  },
  tabs: {
    flexDirection: 'row',
    gap: 18,
    paddingHorizontal: 4,
  },
  tab: {
    paddingBottom: 2,
    borderBottomWidth: 2,
    borderBottomColor: 'transparent',
  },
  state: {
    padding: 24,
    alignItems: 'center',
    gap: 12,
  },
  fab: {
    position: 'absolute',
    right: 16,
  },
  desktopRoot: {
    flex: 1,
    alignItems: 'center',
  },
  desktopInner: {
    flex: 1,
    width: '100%',
    maxWidth: DESKTOP_MAX_WIDTH,
    paddingHorizontal: 24,
    paddingTop: 40,
    paddingBottom: 24,
    gap: 20,
  },
  desktopTitleRow: {
    flexDirection: 'row',
    alignItems: 'flex-end',
    gap: 16,
  },
  desktopChips: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    alignItems: 'center',
    gap: 8,
  },
  chipNote: {
    marginLeft: 4,
  },
  split: {
    flex: 1,
    flexDirection: 'row',
    gap: 20,
    minHeight: 0,
  },
  listPane: {
    width: 420,
    gap: 10,
  },
  desktopList: {
    gap: 10,
    paddingBottom: 8,
  },
  detailPane: {
    flex: 1,
    minWidth: 0,
    borderRadius: Radius.xl,
    overflow: 'hidden',
  },
  placeholder: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
  },
});
