import { Image } from 'expo-image';
import { useLocalSearchParams } from 'expo-router';
import * as ImagePicker from 'expo-image-picker';
import { Heart, ImagePlus, Send, X } from 'lucide-react-native';
import { useEffect, useState } from 'react';
import {
  ActivityIndicator,
  KeyboardAvoidingView,
  Platform,
  Pressable,
  ScrollView,
  StyleSheet,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { CommentRow } from '@/components/comment-row';
import { ThemedText } from '@/components/themed-text';
import { AppInput } from '@/components/ui/app-input';
import { ReportModal, type ReportTarget } from '@/components/report-modal';
import { Avatar } from '@/components/ui/avatar';
import { MaxContentWidth, Radius, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { authorName, uploadForumImage } from '@/lib/forum-api';
import { boxThemes } from '@/lib/theme-style';
import { timeAgo } from '@/lib/utils';
import { useAuthStore } from '@/stores/use-auth-store';
import { useForumStore } from '@/stores/use-forum-store';

export default function TopicScreen() {
  const { id: rawId } = useLocalSearchParams<{ id: string }>();
  return <TopicDetail id={Number(rawId)} />;
}

export function TopicDetail({ id }: { id: number }) {
  const theme = useTheme();
  const insets = useSafeAreaInsets();
  const topic = useForumStore((s) => s.topics[id]);
  const comments = useForumStore((s) => s.comments[id]);
  const loadTopic = useForumStore((s) => s.loadTopic);
  const toggleTopicLike = useForumStore((s) => s.toggleTopicLike);
  const toggleCommentLike = useForumStore((s) => s.toggleCommentLike);
  const addComment = useForumStore((s) => s.addComment);

  const currentUserId = useAuthStore((s) => Number(s.user?.id));
  const [reportTarget, setReportTarget] = useState<ReportTarget | null>(null);
  const [text, setText] = useState('');
  const [replyTo, setReplyTo] = useState<{ commentId: number; author: string } | null>(null);
  const [photo, setPhoto] = useState<ImagePicker.ImagePickerAsset | null>(null);
  const [progress, setProgress] = useState<number | null>(null);
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);

  useEffect(() => {
    if (!Number.isInteger(id)) return;
    loadTopic(id).catch((e: unknown) => setLoadError(e instanceof Error ? e.message : 'Erreur'));
  }, [id, loadTopic]);

  if (!topic || !comments) {
    return (
      <View style={styles.missing}>
        {loadError ? (
          <ThemedText type="small" themeColor="textSecondary">
            {loadError}
          </ThemedText>
        ) : (
          <ActivityIndicator color={theme.brand} />
        )}
      </View>
    );
  }

  const name = authorName(topic.author);
  const tagEmoji = boxThemes.find((t) => t.id === topic.tag?.theme)?.emoji;

  async function pickPhoto() {
    const result = await ImagePicker.launchImageLibraryAsync({ mediaTypes: ['images'], quality: 0.7 });
    if (!result.canceled) setPhoto(result.assets[0]);
  }

  async function submit() {
    if (!text.trim() || sending) return;
    setSending(true);
    setError(null);
    try {
      let imageKey: string | undefined;
      if (photo) {
        setProgress(0);
        imageKey = await uploadForumImage(photo.uri, photo.mimeType, setProgress);
      }
      await addComment(id, { body: text.trim(), parentId: replyTo?.commentId, imageKey });
      setText('');
      setReplyTo(null);
      setPhoto(null);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Envoi impossible');
    } finally {
      setSending(false);
      setProgress(null);
    }
  }

  return (
    <KeyboardAvoidingView
      style={[styles.container, { backgroundColor: theme.background }]}
      behavior={Platform.OS === 'ios' ? 'padding' : undefined}
      keyboardVerticalOffset={Platform.OS === 'ios' ? 90 : 0}>
      <ScrollView contentContainerStyle={styles.scroll}>
        <View style={styles.inner}>
          <View style={styles.header}>
            <Avatar emoji={name.charAt(0).toUpperCase()} size={40} />
            <View style={styles.headerText}>
              <ThemedText type="smallBold">{name}</ThemedText>
              <ThemedText type="small" themeColor="textSecondary">
                {timeAgo(topic.createdAt)}
                {topic.tag ? ` · ${tagEmoji ? `${tagEmoji} ` : ''}${topic.tag.name}` : ''}
              </ThemedText>
            </View>
          </View>

          <ThemedText type="subtitle" style={styles.title}>
            {topic.title}
          </ThemedText>
          <ThemedText type="small">{topic.body}</ThemedText>

          {topic.images.map((image) =>
            image.url ? (
              <Image key={image.key} source={{ uri: image.url }} style={styles.image} contentFit="cover" />
            ) : null,
          )}

          <View style={styles.actionsRow}>
            <Pressable onPress={() => toggleTopicLike(id)} style={styles.likeRow} hitSlop={8}>
              <Heart
                size={17}
                color={topic.likedByMe ? theme.brand : theme.textSecondary}
                fill={topic.likedByMe ? theme.brand : 'none'}
              />
              <ThemedText type="small" themeColor={topic.likedByMe ? 'brand' : 'textSecondary'}>
                {topic.likesCount} j’aime
              </ThemedText>
            </Pressable>
            {topic.author.id !== currentUserId && (
              <Pressable onPress={() => setReportTarget({ type: 'topic', id })} hitSlop={8}>
                <ThemedText type="small" themeColor="textSecondary">
                  Signaler
                </ThemedText>
              </Pressable>
            )}
          </View>

          <View style={[styles.separator, { backgroundColor: theme.backgroundSelected }]} />

          <ThemedText type="smallBold" style={styles.commentsTitle}>
            Commentaires
          </ThemedText>

          <View style={styles.comments}>
            {comments.map((comment) => (
              <View key={comment.id} style={styles.commentGroup}>
                <CommentRow
                  comment={comment}
                  onLike={() => toggleCommentLike(id, comment.id)}
                  onReply={() => setReplyTo({ commentId: comment.id, author: authorName(comment.author) })}
                  onReport={comment.author.id !== currentUserId ? () => setReportTarget({ type: 'comment', id: comment.id }) : undefined}
                />
                {comment.replies.map((reply) => (
                  <CommentRow
                    key={reply.id}
                    comment={reply}
                    nested
                    onLike={() => toggleCommentLike(id, reply.id)}
                    onReport={reply.author.id !== currentUserId ? () => setReportTarget({ type: 'comment', id: reply.id }) : undefined}
                  />
                ))}
              </View>
            ))}
            {comments.length === 0 && (
              <ThemedText type="small" themeColor="textSecondary">
                Soyez la première personne à commenter !
              </ThemedText>
            )}
          </View>
        </View>
      </ScrollView>

      <View
        style={[
          styles.inputBar,
          { backgroundColor: theme.background, borderTopColor: theme.backgroundSelected, paddingBottom: insets.bottom + Spacing.two },
        ]}>
        {replyTo && (
          <View style={[styles.replyBanner, { backgroundColor: theme.brandSoft }]}>
            <ThemedText type="small" style={{ color: theme.brand, flex: 1 }}>
              En réponse à {replyTo.author}
            </ThemedText>
            <Pressable onPress={() => setReplyTo(null)} hitSlop={8}>
              <X size={14} color={theme.brand} />
            </Pressable>
          </View>
        )}
        {photo && (
          <View style={styles.photoRow}>
            <Image source={{ uri: photo.uri }} style={styles.thumb} contentFit="cover" />
            {progress !== null && (
              <ThemedText type="small" themeColor="textSecondary">
                {Math.round(progress * 100)} %
              </ThemedText>
            )}
            <Pressable onPress={() => setPhoto(null)} hitSlop={8} disabled={sending}>
              <X size={14} color={theme.textSecondary} />
            </Pressable>
          </View>
        )}
        {error && (
          <ThemedText type="small" style={{ color: theme.brand }}>
            {error}
          </ThemedText>
        )}
        <View style={styles.inputRow}>
          <Pressable onPress={pickPhoto} hitSlop={8} disabled={sending}>
            <ImagePlus size={22} color={theme.textSecondary} />
          </Pressable>
          <AppInput
            value={text}
            onChangeText={setText}
            placeholder="Écrire un commentaire…"
            style={styles.input}
          />
          <Pressable
            onPress={submit}
            disabled={!text.trim() || sending}
            style={({ pressed }) => [
              styles.send,
              { backgroundColor: theme.primary },
              (!text.trim() || sending || pressed) && styles.sendDisabled,
            ]}>
            <Send size={17} color={theme.onPrimary} />
          </Pressable>
        </View>
      </View>
      <ReportModal target={reportTarget} onClose={() => setReportTarget(null)} />
    </KeyboardAvoidingView>
  );
}

const styles = StyleSheet.create({
  container: {
    flex: 1,
  },
  missing: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
  },
  scroll: {
    padding: Spacing.three,
    alignItems: 'center',
  },
  inner: {
    width: '100%',
    maxWidth: MaxContentWidth,
    gap: Spacing.two,
  },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.two,
  },
  headerText: {
    flex: 1,
  },
  title: {
    fontSize: 22,
    lineHeight: 30,
  },
  image: {
    height: 200,
    borderRadius: Radius.lg,
    marginTop: Spacing.one,
  },
  actionsRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.three,
    marginTop: Spacing.one,
  },
  likeRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.one,
  },
  separator: {
    height: 1,
    marginVertical: Spacing.two,
  },
  commentsTitle: {
    fontSize: 16,
  },
  comments: {
    gap: Spacing.three,
  },
  commentGroup: {
    gap: Spacing.two,
  },
  inputBar: {
    borderTopWidth: 1,
    paddingHorizontal: Spacing.three,
    paddingTop: Spacing.two,
    gap: Spacing.two,
  },
  replyBanner: {
    flexDirection: 'row',
    alignItems: 'center',
    borderRadius: Radius.md,
    paddingVertical: Spacing.one,
    paddingHorizontal: Spacing.two,
  },
  inputRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.two,
  },
  input: {
    flex: 1,
    borderRadius: Radius.full,
    paddingVertical: Spacing.two + 2,
    paddingHorizontal: Spacing.three,
  },

  send: {
    width: 40,
    height: 40,
    borderRadius: Radius.full,
    alignItems: 'center',
    justifyContent: 'center',
  },
  photoRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.two,
  },
  thumb: {
    width: 44,
    height: 44,
    borderRadius: Radius.md,
  },
  sendDisabled: {
    opacity: 0.5,
  },
});
