import { Image } from 'expo-image';
import * as ImagePicker from 'expo-image-picker';
import { Stack, useLocalSearchParams } from 'expo-router';
import { Heart, ImagePlus, MessageCircle, Send, X } from 'lucide-react-native';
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
import { CText } from '@/components/community/c-text';
import { CInput } from '@/components/community/form-field';
import { IconButton } from '@/components/community/icon-button';
import { InitialsAvatar } from '@/components/community/initials-avatar';
import { PillButton } from '@/components/community/pill-button';
import { TagBadge } from '@/components/community/tag-badge';
import { TopBar } from '@/components/community/top-bar';
import { ReportModal, type ReportTarget } from '@/components/report-modal';
import { CommunityColors, CommunityRadius, CommunitySkyFill } from '@/constants/community-style';
import { MaxContentWidth } from '@/constants/theme';
import { pluralize, tagLabel, tagToneFor } from '@/lib/community';
import { authorName, uploadForumImage } from '@/lib/forum-api';
import { timeAgo } from '@/lib/utils';
import { useAuthStore } from '@/stores/use-auth-store';
import { useForumStore } from '@/stores/use-forum-store';

export default function TopicScreen() {
  const { id: rawId } = useLocalSearchParams<{ id: string }>();
  return (
    <>
      <Stack.Screen options={{ headerShown: false }} />
      <TopicDetail id={Number(rawId)} />
    </>
  );
}

export function TopicDetail({ id, embedded }: { id: number; embedded?: boolean }) {
  const insets = useSafeAreaInsets();
  const topic = useForumStore((s) => s.topics[id]);
  const comments = useForumStore((s) => s.comments[id]);
  const loadTopic = useForumStore((s) => s.loadTopic);
  const toggleTopicLike = useForumStore((s) => s.toggleTopicLike);
  const toggleCommentLike = useForumStore((s) => s.toggleCommentLike);
  const addComment = useForumStore((s) => s.addComment);

  const currentUserId = useAuthStore((s) => Number(s.user?.id));
  const currentUser = useAuthStore((s) => s.user);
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
      <View style={[styles.container, !embedded && styles.page]}>
        {!embedded && <TopBar title="Sujet" />}
        <View style={styles.missing}>
          {loadError ? <CText variant="small">{loadError}</CText> : <ActivityIndicator color={CommunityColors.ink} />}
        </View>
      </View>
    );
  }

  const name = authorName(topic.author);
  const photos = topic.images.filter((image) => image.url);
  const tag = topic.tag ? <TagBadge label={tagLabel(topic.tag.name)} tone={tagToneFor(topic.tag.theme)} /> : null;
  const canSend = !!text.trim() && !sending;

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

  const post = (
    <View style={embedded ? styles.postEmbedded : styles.post}>
      <View style={styles.row}>
        <InitialsAvatar name={name} seed={topic.author.username} size={embedded ? 44 : 36} />
        <View style={styles.grow}>
          <CText variant={embedded ? 'bodyStrong' : 'smallStrong'}>{name}</CText>
          <CText variant="caption">{timeAgo(topic.createdAt)}</CText>
        </View>
        {embedded ? tag : null}
      </View>

      <CText variant={embedded ? 'h3' : 'h5'} style={embedded ? styles.titleEmbedded : styles.title}>
        {topic.title}
      </CText>
      <CText variant={embedded ? 'body' : 'small'}>{topic.body}</CText>

      {photos.length > 0 && (
        <View style={styles.photos}>
          {photos.map((image) => (
            <Image
              key={image.key}
              source={{ uri: image.url }}
              style={embedded ? styles.photoEmbedded : styles.photo}
              contentFit="cover"
            />
          ))}
        </View>
      )}

      <View style={styles.row}>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={topic.likedByMe ? 'Je n’aime plus' : 'J’aime'}
          accessibilityState={{ selected: topic.likedByMe }}
          onPress={() => toggleTopicLike(id)}
          style={[styles.likePill, topic.likedByMe ? styles.likePillOn : styles.likePillOff]}>
          <Heart
            size={18}
            color={topic.likedByMe ? CommunityColors.red700 : CommunityColors.ink}
            fill={topic.likedByMe ? CommunityColors.red500 : 'none'}
          />
          <CText
            variant={topic.likedByMe ? 'smallStrong' : 'small'}
            color={topic.likedByMe ? CommunityColors.red700 : CommunityColors.ink}>
            {embedded ? `${topic.likesCount} j’aime` : topic.likesCount}
          </CText>
        </Pressable>
        <View style={styles.repliesCount}>
          <MessageCircle size={18} color={CommunityColors.ink} />
          <CText variant="small">{pluralize(topic.commentsCount, 'réponse')}</CText>
        </View>
        {topic.author.id !== currentUserId && (
          <Pressable
            accessibilityRole="button"
            onPress={() => setReportTarget({ type: 'topic', id })}
            hitSlop={8}
            style={styles.reportLink}>
            <CText variant="caption">Signaler</CText>
          </Pressable>
        )}
      </View>
    </View>
  );

  const bubbleColor = embedded ? CommunityColors.cream : CommunityColors.white;

  const commentsList = (
    <View style={styles.comments}>
      {comments.map((comment) => (
        <CommentRow
          key={comment.id}
          comment={comment}
          bubbleColor={bubbleColor}
          onLike={() => toggleCommentLike(id, comment.id)}
          onReply={() => setReplyTo({ commentId: comment.id, author: authorName(comment.author) })}
          onReport={
            comment.author.id !== currentUserId ? () => setReportTarget({ type: 'comment', id: comment.id }) : undefined
          }>
          {comment.replies.map((reply) => (
            <CommentRow
              key={reply.id}
              comment={reply}
              nested
              bubbleColor={bubbleColor}
              onLike={() => toggleCommentLike(id, reply.id)}
              onReport={
                reply.author.id !== currentUserId ? () => setReportTarget({ type: 'comment', id: reply.id }) : undefined
              }
            />
          ))}
        </CommentRow>
      ))}
      {comments.length === 0 && <CText variant="small">Soyez la première personne à commenter !</CText>}
    </View>
  );

  const composerExtras = (
    <>
      {replyTo && (
        <View style={styles.replyRow}>
          <CText variant="caption" style={styles.grow}>
            Réponse à <CText variant="captionStrong">{replyTo.author}</CText>
          </CText>
          <Pressable accessibilityRole="button" accessibilityLabel="Annuler la réponse" onPress={() => setReplyTo(null)} hitSlop={8}>
            <X size={14} color={CommunityColors.ink} />
          </Pressable>
        </View>
      )}
      {photo && (
        <View style={styles.row}>
          <Image source={{ uri: photo.uri }} style={styles.thumb} contentFit="cover" />
          {progress !== null && <CText variant="caption">{Math.round(progress * 100)} %</CText>}
          <Pressable accessibilityRole="button" accessibilityLabel="Retirer la photo" onPress={() => setPhoto(null)} hitSlop={8} disabled={sending}>
            <X size={14} color={CommunityColors.ink} />
          </Pressable>
        </View>
      )}
      {error && (
        <CText variant="small" color={CommunityColors.red700}>
          {error}
        </CText>
      )}
    </>
  );

  const composer = embedded ? (
    <View style={styles.composerEmbedded}>
      {composerExtras}
      <View style={styles.composerRowTop}>
        <InitialsAvatar name={currentUser?.displayName ?? ''} seed={currentUser?.username ?? undefined} size={36} />
        <CInput
          value={text}
          onChangeText={setText}
          placeholder={replyTo ? `Répondre à ${replyTo.author}…` : 'Écris un commentaire…'}
          multiline
          radius={CommunityRadius.card}
          style={styles.composerTextarea}
        />
        <IconButton icon={ImagePlus} tone="blue" style={CommunitySkyFill} label="Ajouter une photo" onPress={pickPhoto} disabled={sending} />
        <PillButton label="Publier" disabled={!canSend} onPress={submit} />
      </View>
    </View>
  ) : (
    <View style={[styles.composer, { paddingBottom: Math.max(insets.bottom, 12) + 8 }]}>
      {composerExtras}
      <View style={styles.composerRow}>
        <CInput
          value={text}
          onChangeText={setText}
          placeholder={replyTo ? `Répondre à ${replyTo.author}…` : 'Écris un commentaire…'}
          tone="cream"
          radius={CommunityRadius.pill}
          style={styles.composerInput}
          onSubmitEditing={submit}
        />
        <IconButton icon={ImagePlus} tone="blue" style={CommunitySkyFill} label="Ajouter une photo" onPress={pickPhoto} disabled={sending} />
        <IconButton icon={Send} tone="yellow" label="Envoyer" onPress={submit} disabled={!canSend} />
      </View>
    </View>
  );

  if (embedded) {
    return (
      <View style={styles.container}>
        <ScrollView contentContainerStyle={styles.scrollEmbedded}>
          {post}
          <View style={styles.divider} />
          {commentsList}
        </ScrollView>
        {composer}
        <ReportModal target={reportTarget} onClose={() => setReportTarget(null)} />
      </View>
    );
  }

  return (
    <KeyboardAvoidingView
      style={[styles.container, styles.page]}
      behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
      <TopBar title="Sujet" right={tag} />
      <ScrollView contentContainerStyle={styles.scroll}>
        <View style={styles.inner}>
          {post}
          {commentsList}
        </View>
      </ScrollView>
      {composer}
      <ReportModal target={reportTarget} onClose={() => setReportTarget(null)} />
    </KeyboardAvoidingView>
  );
}

const styles = StyleSheet.create({
  container: {
    flex: 1,
  },
  page: {
    backgroundColor: CommunityColors.cream,
  },
  missing: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
  },
  scroll: {
    paddingHorizontal: 16,
    paddingBottom: 16,
    alignItems: 'center',
  },
  scrollEmbedded: {
    padding: 24,
    gap: 16,
  },
  inner: {
    width: '100%',
    maxWidth: MaxContentWidth,
    gap: 12,
  },
  grow: {
    flex: 1,
  },
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
  },
  post: {
    backgroundColor: CommunityColors.white,
    borderRadius: CommunityRadius.card,
    padding: 14,
    gap: 10,
  },
  postEmbedded: {
    gap: 16,
  },
  title: {
    fontSize: 20,
    lineHeight: 25,
  },
  titleEmbedded: {
    fontSize: 28,
    lineHeight: 34,
  },
  photos: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 10,
  },
  photo: {
    width: '100%',
    height: 160,
    borderRadius: 12,
  },
  photoEmbedded: {
    width: '48%',
    aspectRatio: 4 / 3,
    borderRadius: 14,
  },
  likePill: {
    height: 36,
    paddingHorizontal: 12,
    borderRadius: CommunityRadius.pill,
    borderWidth: 1,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
  },
  likePillOn: {
    backgroundColor: CommunityColors.pink100,
    borderColor: CommunityColors.red200,
  },
  likePillOff: {
    backgroundColor: CommunityColors.white,
    borderColor: CommunityColors.pink500,
  },
  repliesCount: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    paddingHorizontal: 4,
  },
  reportLink: {
    marginLeft: 'auto',
  },
  divider: {
    height: 1,
    backgroundColor: CommunityColors.pink100,
  },
  comments: {
    gap: 12,
  },
  composer: {
    paddingHorizontal: 16,
    paddingTop: 10,
    backgroundColor: CommunityColors.white,
    borderTopWidth: 1,
    borderTopColor: CommunityColors.pink100,
    gap: 6,
  },
  composerEmbedded: {
    paddingHorizontal: 24,
    paddingVertical: 16,
    borderTopWidth: 1,
    borderTopColor: CommunityColors.pink100,
    gap: 8,
  },
  composerRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
  },
  composerRowTop: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: 10,
  },
  composerInput: {
    flex: 1,
    height: 44,
  },
  composerTextarea: {
    flex: 1,
    minHeight: 44,
    maxHeight: 120,
    paddingVertical: 10,
  },
  replyRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
  },
  thumb: {
    width: 44,
    height: 44,
    borderRadius: 10,
  },
});
