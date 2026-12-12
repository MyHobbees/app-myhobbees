import { Image } from 'expo-image';
import { useRouter } from 'expo-router';
import { Heart, MessageCircle } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';

import { CText } from '@/components/community/c-text';
import { InitialsAvatar } from '@/components/community/initials-avatar';
import { TagBadge } from '@/components/community/tag-badge';
import { CommunityColors, CommunityRadius } from '@/constants/community-style';
import { useIsDesktop } from '@/hooks/use-is-desktop';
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
        style={[styles.compact, { borderColor: selected ? CommunityColors.yellow500 : 'transparent' }]}>
        <View style={styles.row}>
          <InitialsAvatar name={name} seed={topic.author.username} size={28} />
          <CText variant="smallStrong" style={styles.grow} numberOfLines={1}>
            {name}
          </CText>
          {topic.tag ? <TagBadge label={tagLabel(topic.tag.name)} tone={tagToneFor(topic.tag.theme)} /> : null}
        </View>
        <CText variant="title">{topic.title}</CText>
        <View style={styles.metaRow}>
          <CText variant="caption">{timeAgo(topic.createdAt)}</CText>
          <CText variant="caption">{topic.likesCount} j’aime</CText>
          <CText variant="caption">{pluralize(topic.commentsCount, 'réponse')}</CText>
        </View>
      </Pressable>
    );
  }

  return (
    <Pressable accessibilityRole="button" onPress={open} style={styles.card}>
      <View style={styles.row}>
        <InitialsAvatar name={name} seed={topic.author.username} size={36} />
        <View style={styles.grow}>
          <CText variant="smallStrong" numberOfLines={1}>
            {name}
          </CText>
          <CText variant="caption">{timeAgo(topic.createdAt)}</CText>
        </View>
        {topic.tag ? <TagBadge label={tagLabel(topic.tag.name)} tone={tagToneFor(topic.tag.theme)} /> : null}
      </View>

      <CText variant="title">{topic.title}</CText>
      {topic.body ? (
        <CText variant="small" numberOfLines={2}>
          {topic.body}
        </CText>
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
            color={topic.likedByMe ? CommunityColors.red700 : CommunityColors.ink}
            fill={topic.likedByMe ? CommunityColors.red500 : 'none'}
          />
          <CText variant="small">{topic.likesCount}</CText>
        </Pressable>
        <View style={styles.action}>
          <MessageCircle size={18} color={CommunityColors.ink} />
          <CText variant="small">{pluralize(topic.commentsCount, 'réponse')}</CText>
        </View>
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  card: {
    backgroundColor: CommunityColors.white,
    borderRadius: CommunityRadius.card,
    padding: 14,
    gap: 10,
  },
  compact: {
    backgroundColor: CommunityColors.white,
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
