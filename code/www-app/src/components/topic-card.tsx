import { Image } from 'expo-image';
import { useRouter } from 'expo-router';
import { Heart, MessageCircle } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { Avatar } from '@/components/ui/avatar';
import { Badge } from '@/components/ui/badge';
import { Radius } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { useTheme } from '@/hooks/use-theme';
import { authorName, type Topic } from '@/lib/forum-api';
import { pluralize, tagLabel, tagToneFor } from '@/lib/community';
import { timeAgo } from '@/lib/utils';
import { useForumStore } from '@/stores/use-forum-store';

type TopicCardProps = {
  topic: Topic;
  onSelect?: (id: number) => void;
  selected?: boolean;
};

export function TopicCard({ topic, onSelect, selected }: TopicCardProps) {
  const router = useRouter();
  const theme = useTheme();
  const desktop = useIsDesktop();
  const toggleTopicLike = useForumStore((s) => s.toggleTopicLike);
  const name = authorName(topic.author);
  const photos = topic.images.filter((image) => image.url).slice(0, 2);
  const open = () => (onSelect ? onSelect(topic.id) : router.push(`/community/topic/${topic.id}`));

  if (desktop) {
    return (
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ selected: !!selected }}
        onPress={open}
        style={[styles.compact, { backgroundColor: theme.backgroundElement, borderColor: selected ? theme.gold : 'transparent' }]}>
        <View style={styles.row}>
          <Avatar name={name} seed={topic.author.username} size={28} />
          <ThemedText type="smallBold" style={styles.grow} numberOfLines={1}>
            {name}
          </ThemedText>
          {topic.tag ? <Badge label={tagLabel(topic.tag.name)} tone={tagToneFor(topic.tag.theme)} /> : null}
        </View>
        <ThemedText type="h6">{topic.title}</ThemedText>
        <View style={styles.metaRow}>
          <ThemedText type="caption">{timeAgo(topic.createdAt)}</ThemedText>
          <ThemedText type="caption">{topic.likesCount} j’aime</ThemedText>
          <ThemedText type="caption">{pluralize(topic.commentsCount, 'réponse')}</ThemedText>
        </View>
      </Pressable>
    );
  }

  return (
    <Pressable accessibilityRole="button" onPress={open} style={[styles.card, { backgroundColor: theme.backgroundElement }]}>
      <View style={styles.row}>
        <Avatar name={name} seed={topic.author.username} size={36} />
        <View style={styles.grow}>
          <ThemedText type="smallBold" numberOfLines={1}>
            {name}
          </ThemedText>
          <ThemedText type="caption">{timeAgo(topic.createdAt)}</ThemedText>
        </View>
        {topic.tag ? <Badge label={tagLabel(topic.tag.name)} tone={tagToneFor(topic.tag.theme)} /> : null}
      </View>

      <ThemedText type="h6">{topic.title}</ThemedText>
      {topic.body ? (
        <ThemedText type="small" numberOfLines={2}>
          {topic.body}
        </ThemedText>
      ) : null}

      {photos.length > 0 && (
        <View style={styles.photos}>
          {photos.map((photo) => (
            <Image key={photo.key} source={{ uri: photo.url }} style={styles.photo} contentFit="cover" />
          ))}
        </View>
      )}

      <View style={styles.footer}>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="J’aime"
          onPress={() => toggleTopicLike(topic.id)}
          hitSlop={8}
          style={styles.action}>
          <Heart
            size={18}
            color={topic.likedByMe ? theme.brandDeep : theme.text}
            fill={topic.likedByMe ? theme.brand : 'none'}
          />
          <ThemedText type="small">{topic.likesCount}</ThemedText>
        </Pressable>
        <View style={styles.action}>
          <MessageCircle size={18} color={theme.text} />
          <ThemedText type="small">{pluralize(topic.commentsCount, 'réponse')}</ThemedText>
        </View>
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  card: {
    borderRadius: Radius.card,
    padding: 14,
    gap: 10,
  },
  compact: {
    borderRadius: 18,
    borderWidth: 2,
    padding: 14,
    gap: 8,
  },
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
  },
  grow: {
    flex: 1,
  },
  metaRow: {
    flexDirection: 'row',
    gap: 14,
  },
  photos: {
    flexDirection: 'row',
    gap: 6,
  },
  photo: {
    flex: 1,
    height: 92,
    borderRadius: 10,
  },
  footer: {
    flexDirection: 'row',
    gap: 16,
  },
  action: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
  },
});
