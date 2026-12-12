import { Image } from 'expo-image';
import { useRouter } from 'expo-router';
import { Heart, MessageCircle } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { Avatar } from '@/components/ui/avatar';
import { Radius, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { authorName, type Topic } from '@/lib/forum-api';
import { boxThemes } from '@/lib/theme-style';
import { timeAgo } from '@/lib/utils';
import { useForumStore } from '@/stores/use-forum-store';

export function TopicCard({ topic, onSelect, selected }: { topic: Topic; onSelect?: (id: number) => void; selected?: boolean }) {
  const router = useRouter();
  const theme = useTheme();
  const toggleTopicLike = useForumStore((s) => s.toggleTopicLike);
  const tagEmoji = boxThemes.find((t) => t.id === topic.tag?.theme)?.emoji;
  const name = authorName(topic.author);
  const cover = topic.images[0]?.url;

  return (
    <Pressable
      onPress={() => (onSelect ? onSelect(topic.id) : router.push(`/community/topic/${topic.id}`))}
      style={({ pressed }) => [
        styles.card,
        { backgroundColor: theme.backgroundElement },
        { borderColor: selected ? theme.brand : 'transparent' },
        pressed && styles.pressed,
      ]}>
      <View style={styles.header}>
        <Avatar emoji={name.charAt(0).toUpperCase()} size={36} />
        <View style={styles.headerText}>
          <ThemedText type="smallBold">{name}</ThemedText>
          <ThemedText type="small" themeColor="textSecondary">
            {timeAgo(topic.createdAt)}
          </ThemedText>
        </View>
        {topic.tag && (
          <View style={[styles.tag, { backgroundColor: theme.brandSoft }]}>
            <ThemedText type="small" style={{ color: theme.brand, fontSize: 12 }}>
              {tagEmoji ? `${tagEmoji} ` : ''}
              {topic.tag.name}
            </ThemedText>
          </View>
        )}
      </View>

      <ThemedText type="smallBold" style={styles.title}>
        {topic.title}
      </ThemedText>
      <ThemedText type="small" themeColor="textSecondary" numberOfLines={2}>
        {topic.body}
      </ThemedText>

      {cover && <Image source={{ uri: cover }} style={styles.image} contentFit="cover" />}

      <View style={styles.footer}>
        <Pressable onPress={() => toggleTopicLike(topic.id)} hitSlop={8} style={styles.action}>
          <Heart
            size={16}
            color={topic.likedByMe ? theme.brand : theme.textSecondary}
            fill={topic.likedByMe ? theme.brand : 'none'}
          />
          <ThemedText type="small" themeColor={topic.likedByMe ? 'brand' : 'textSecondary'}>
            {topic.likesCount}
          </ThemedText>
        </Pressable>
        <View style={styles.action}>
          <MessageCircle size={16} color={theme.textSecondary} />
          <ThemedText type="small" themeColor="textSecondary">
            {topic.commentsCount}
          </ThemedText>
        </View>
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  card: {
    borderWidth: 2,
    borderRadius: Radius.lg,
    padding: Spacing.three,
    gap: Spacing.two,
  },
  pressed: {
    opacity: 0.85,
  },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.two,
  },
  headerText: {
    flex: 1,
  },
  tag: {
    paddingVertical: 3,
    paddingHorizontal: Spacing.two,
    borderRadius: Radius.full,
  },
  title: {
    fontSize: 16,
  },
  image: {
    height: 160,
    borderRadius: Radius.md,
    marginTop: Spacing.one,
  },
  footer: {
    flexDirection: 'row',
    gap: Spacing.four,
    marginTop: Spacing.one,
  },
  action: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.one,
  },
});
