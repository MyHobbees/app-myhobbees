import { useRouter } from 'expo-router';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { ActivityIndicator, FlatList, Platform, ScrollView, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { ScreenHeader } from '@/components/screen-header';
import { ThemedText } from '@/components/themed-text';
import { TopicCard } from '@/components/topic-card';
import { AppButton } from '@/components/ui/app-button';
import { Chip } from '@/components/ui/chip';
import { BottomTabInset, MaxContentWidth, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { boxThemes } from '@/lib/theme-style';
import { emptyFeed, feedKey, useForumStore, type FeedParams } from '@/stores/use-forum-store';

type Tab = 'recent' | 'popular' | 'mine';

const tabs: { id: Tab; label: string }[] = [
  { id: 'recent', label: 'Récents' },
  { id: 'popular', label: 'Populaires' },
  { id: 'mine', label: 'Mes sujets' },
];

export default function CommunityScreen() {
  const router = useRouter();
  const theme = useTheme();
  const insets = useSafeAreaInsets();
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

  const paddingTop = Platform.OS === 'ios' ? Spacing.three : insets.top + Spacing.three;
  const paddingBottom =
    Platform.OS === 'ios' ? Spacing.five : BottomTabInset + insets.bottom + Spacing.five;

  const items = feed.ids.map((id) => topics[id]).filter(Boolean);

  const header = (
    <View style={styles.header}>
      <ScreenHeader title="Communauté" subtitle="Partagez vos créations et vos astuces" />

      <AppButton label="+ Nouveau sujet" onPress={() => router.push('/community/new')} style={styles.newButton} />

      <View style={styles.row}>
        {tabs.map((t) => (
          <Chip key={t.id} label={t.label} selected={tab === t.id} onPress={() => setTab(t.id)} />
        ))}
      </View>

      <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.row}>
        <Chip label="Tous" selected={tag === null} onPress={() => setTag(null)} />
        {boxTags.map((box) => (
          <Chip
            key={box.id}
            label={box.name}
            emoji={boxThemes.find((t) => t.id === box.theme)?.emoji}
            selected={tag === box.id}
            onPress={() => setTag(tag === box.id ? null : box.id)}
          />
        ))}
      </ScrollView>
    </View>
  );

  return (
    <FlatList
      style={{ backgroundColor: theme.background }}
      contentContainerStyle={[styles.content, { paddingTop, paddingBottom }]}
      data={items}
      keyExtractor={(topic) => String(topic.id)}
      renderItem={({ item }) => (
        <View style={styles.item}>
          <TopicCard topic={item} />
        </View>
      )}
      ListHeaderComponent={header}
      ListEmptyComponent={
        feed.loading ? null : feed.error ? (
          <View style={styles.item}>
            <ThemedText type="small" themeColor="textSecondary">
              {feed.error}
            </ThemedText>
            <AppButton label="Réessayer" variant="secondary" onPress={() => loadFeed(params)} style={styles.newButton} />
          </View>
        ) : (
          <View style={styles.item}>
            <ThemedText type="small" themeColor="textSecondary">
              Aucun sujet pour le moment.
            </ThemedText>
          </View>
        )
      }
      ListFooterComponent={
        feed.loading ? (
          <View style={styles.item}>
            <ActivityIndicator color={theme.brand} />
          </View>
        ) : null
      }
      onEndReached={onEndReached}
      onEndReachedThreshold={0.5}
      refreshing={feed.loading && feed.ids.length === 0}
      onRefresh={() => loadFeed(params)}
    />
  );
}

const styles = StyleSheet.create({
  content: {
    paddingHorizontal: 20,
    alignItems: 'center',
  },
  header: {
    width: '100%',
    maxWidth: MaxContentWidth,
    gap: Spacing.three,
    marginBottom: Spacing.three,
  },
  item: {
    width: '100%',
    maxWidth: MaxContentWidth,
    marginBottom: Spacing.three,
  },
  newButton: {
    alignSelf: 'flex-start',
  },
  row: {
    flexDirection: 'row',
    gap: Spacing.two,
  },
});
