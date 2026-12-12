import { Image } from 'expo-image';
import { Heart } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { Avatar } from '@/components/ui/avatar';
import { Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { authorName, type ForumComment } from '@/lib/forum-api';
import { timeAgo } from '@/lib/utils';

type CommentRowProps = {
  comment: ForumComment;
  nested?: boolean;
  onLike: () => void;
  onReply?: () => void;
  onReport?: () => void;
};

export function CommentRow({ comment, nested, onLike, onReply, onReport }: CommentRowProps) {
  const theme = useTheme();
  const name = authorName(comment.author);
  const removed = comment.body === '';

  return (
    <View style={[styles.row, nested && { marginLeft: Spacing.five, borderLeftColor: theme.backgroundSelected, borderLeftWidth: 2, paddingLeft: Spacing.three }]}>
      <Avatar emoji={name.charAt(0).toUpperCase()} size={30} />
      <View style={styles.body}>
        <View style={styles.meta}>
          <ThemedText type="smallBold" style={styles.name}>
            {name}
          </ThemedText>
          <ThemedText type="small" themeColor="textSecondary" style={styles.time}>
            {timeAgo(comment.createdAt)}
          </ThemedText>
        </View>
        <ThemedText type="small" themeColor={removed ? 'textSecondary' : undefined}>
          {removed ? 'Commentaire supprimé' : comment.body}
        </ThemedText>
        {comment.imageUrl && <Image source={{ uri: comment.imageUrl }} style={styles.image} contentFit="cover" />}
        <View style={styles.actions}>
          <Pressable onPress={onLike} hitSlop={8} style={styles.action}>
            <Heart
              size={13}
              color={comment.likedByMe ? theme.brand : theme.textSecondary}
              fill={comment.likedByMe ? theme.brand : 'none'}
            />
            <ThemedText type="small" themeColor={comment.likedByMe ? 'brand' : 'textSecondary'}>
              {comment.likesCount}
            </ThemedText>
          </Pressable>
          {onReply && (
            <Pressable onPress={onReply} hitSlop={8}>
              <ThemedText type="small" style={{ color: theme.brand }}>
                Répondre
              </ThemedText>
            </Pressable>
          )}
          {onReport && !removed && (
            <Pressable onPress={onReport} hitSlop={8}>
              <ThemedText type="small" themeColor="textSecondary">
                Signaler
              </ThemedText>
            </Pressable>
          )}
        </View>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  row: {
    flexDirection: 'row',
    gap: Spacing.two,
  },
  body: {
    flex: 1,
    gap: 2,
  },
  meta: {
    flexDirection: 'row',
    alignItems: 'baseline',
    gap: Spacing.two,
  },
  name: {
    fontSize: 13,
  },
  time: {
    fontSize: 12,
  },
  image: {
    height: 140,
    borderRadius: 12,
    marginTop: Spacing.one,
  },
  actions: {
    flexDirection: 'row',
    gap: Spacing.three,
    marginTop: 2,
  },
  action: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
  },
});
