import { Image } from 'expo-image';
import type { ReactNode } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { Avatar } from '@/components/ui/avatar';
import { useTheme } from '@/hooks/use-theme';
import { authorName, type ForumComment } from '@/lib/forum-api';
import { timeAgo } from '@/lib/utils';

type CommentRowProps = {
  comment: ForumComment;
  nested?: boolean;
  bubbleColor?: string;
  onLike: () => void;
  onReply?: () => void;
  onReport?: () => void;
  children?: ReactNode;
};

export function CommentRow({
  comment,
  nested,
  bubbleColor,
  onLike,
  onReply,
  onReport,
  children,
}: CommentRowProps) {
  const theme = useTheme();
  const name = authorName(comment.author);
  const removed = comment.body === '';

  return (
    <View style={[styles.row, nested && styles.nested]}>
      <Avatar name={name} seed={comment.author.username} size={nested ? 26 : 32} />
      <View style={styles.column}>
        <View style={[styles.bubble, { backgroundColor: bubbleColor ?? theme.backgroundElement }, nested && styles.bubbleNested]}>
          <ThemedText type="smallBold">{name}</ThemedText>
          <ThemedText type="small" style={removed && styles.removed}>
            {removed ? 'Commentaire supprimé' : comment.body}
          </ThemedText>
          {comment.imageUrl ? (
            <Image source={{ uri: comment.imageUrl }} style={styles.image} contentFit="cover" />
          ) : null}
        </View>
        <View style={styles.meta}>
          <ThemedText type="caption">{timeAgo(comment.createdAt)}</ThemedText>
          <Pressable accessibilityRole="button" accessibilityLabel="J’aime" onPress={onLike} hitSlop={8}>
            <ThemedText type="captionBold" color={comment.likedByMe ? theme.brandDeep : theme.text}>
              {comment.likesCount} j’aime
            </ThemedText>
          </Pressable>
          {onReply ? (
            <Pressable accessibilityRole="button" onPress={onReply} hitSlop={8}>
              <ThemedText type="captionBold" color={theme.brandDeep}>
                Répondre
              </ThemedText>
            </Pressable>
          ) : null}
          {onReport && !removed ? (
            <Pressable accessibilityRole="button" onPress={onReport} hitSlop={8}>
              <ThemedText type="caption">Signaler</ThemedText>
            </Pressable>
          ) : null}
        </View>
        {children}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  row: {
    flexDirection: 'row',
    gap: 10,
  },
  nested: {
    gap: 8,
    marginTop: 6,
  },
  column: {
    flex: 1,
    minWidth: 0,
    gap: 4,
  },
  bubble: {
    borderTopLeftRadius: 4,
    borderTopRightRadius: 16,
    borderBottomLeftRadius: 16,
    borderBottomRightRadius: 16,
    paddingVertical: 10,
    paddingHorizontal: 12,
    gap: 2,
  },
  bubbleNested: {
    paddingVertical: 8,
  },
  removed: {
    opacity: 0.6,
  },
  image: {
    height: 140,
    borderRadius: 12,
    marginTop: 6,
  },
  meta: {
    flexDirection: 'row',
    gap: 14,
    paddingLeft: 4,
  },
});
