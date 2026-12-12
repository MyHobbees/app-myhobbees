import { Image } from 'expo-image';
import type { ReactNode } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';

import { CText } from '@/components/community/c-text';
import { InitialsAvatar } from '@/components/community/initials-avatar';
import { CommunityColors } from '@/constants/community-style';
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
  bubbleColor = CommunityColors.white,
  onLike,
  onReply,
  onReport,
  children,
}: CommentRowProps) {
  const name = authorName(comment.author);
  const removed = comment.body === '';

  return (
    <View style={[styles.row, nested && styles.nested]}>
      <InitialsAvatar name={name} seed={comment.author.username} size={nested ? 26 : 32} />
      <View style={styles.column}>
        <View style={[styles.bubble, { backgroundColor: bubbleColor }, nested && styles.bubbleNested]}>
          <CText variant="smallStrong">{name}</CText>
          <CText variant="small" style={removed && styles.removed}>
            {removed ? 'Commentaire supprimé' : comment.body}
          </CText>
          {comment.imageUrl ? (
            <Image source={{ uri: comment.imageUrl }} style={styles.image} contentFit="cover" />
          ) : null}
        </View>
        <View style={styles.meta}>
          <CText variant="caption">{timeAgo(comment.createdAt)}</CText>
          <Pressable accessibilityRole="button" accessibilityLabel="J’aime" onPress={onLike} hitSlop={8}>
            <CText variant="captionStrong" color={comment.likedByMe ? CommunityColors.red700 : CommunityColors.ink}>
              {comment.likesCount} j’aime
            </CText>
          </Pressable>
          {onReply ? (
            <Pressable accessibilityRole="button" onPress={onReply} hitSlop={8}>
              <CText variant="captionStrong" color={CommunityColors.red700}>
                Répondre
              </CText>
            </Pressable>
          ) : null}
          {onReport && !removed ? (
            <Pressable accessibilityRole="button" onPress={onReport} hitSlop={8}>
              <CText variant="caption">Signaler</CText>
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
