import { Image } from 'expo-image';
import * as ImagePicker from 'expo-image-picker';
import { useRouter } from 'expo-router';
import { useEffect, useState } from 'react';
import { Pressable, ScrollView, StyleSheet, View } from 'react-native';

import { DialogFrame } from '@/components/dialog-frame';
import { ThemedText } from '@/components/themed-text';
import { AppButton } from '@/components/ui/app-button';
import { AppInput } from '@/components/ui/app-input';
import { Chip } from '@/components/ui/chip';
import { MaxContentWidth, Radius, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { uploadForumImage } from '@/lib/forum-api';
import { boxThemes } from '@/lib/theme-style';
import { useForumStore } from '@/stores/use-forum-store';

const MAX_PHOTOS = 4;

export default function NewTopicScreen() {
  const router = useRouter();
  const theme = useTheme();
  const createTopic = useForumStore((s) => s.createTopic);
  const boxTags = useForumStore((s) => s.boxTags);
  const loadBoxTags = useForumStore((s) => s.loadBoxTags);

  const [title, setTitle] = useState('');
  const [body, setBody] = useState('');
  const [photos, setPhotos] = useState<ImagePicker.ImagePickerAsset[]>([]);
  const [progress, setProgress] = useState<number[]>([]);
  const [tagId, setTagId] = useState<number | null>(null);
  const [publishing, setPublishing] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    loadBoxTags();
  }, [loadBoxTags]);

  async function pickImages() {
    const result = await ImagePicker.launchImageLibraryAsync({
      mediaTypes: ['images'],
      quality: 0.7,
      allowsMultipleSelection: true,
      selectionLimit: MAX_PHOTOS - photos.length,
    });
    if (!result.canceled) {
      setPhotos((current) => [...current, ...result.assets].slice(0, MAX_PHOTOS));
    }
  }

  async function publish() {
    if (publishing) return;
    setPublishing(true);
    setError(null);
    setProgress(photos.map(() => 0));
    try {
      const imageKeys: string[] = [];
      for (let index = 0; index < photos.length; index++) {
        const photo = photos[index];
        const key = await uploadForumImage(photo.uri, photo.mimeType, (ratio) =>
          setProgress((current) => current.map((value, i) => (i === index ? ratio : value))),
        );
        imageKeys.push(key);
      }
      const topic = await createTopic({
        title: title.trim(),
        body: body.trim(),
        imageKeys,
        boxPlanId: tagId ?? undefined,
      });
      router.replace(`/community/topic/${topic.id}`);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Publication impossible');
      setPublishing(false);
    }
  }

  return (
    <DialogFrame title="Nouveau sujet">
    <ScrollView
      style={{ backgroundColor: theme.background }}
      contentContainerStyle={styles.scroll}>
      <View style={styles.inner}>
        <AppInput
          value={title}
          onChangeText={setTitle}
          placeholder="Titre de votre sujet"
          maxLength={120}
          style={styles.titleInput}
        />
        <AppInput
          value={body}
          onChangeText={setBody}
          placeholder="Racontez votre création, posez votre question…"
          multiline
          maxLength={5000}
          style={styles.bodyInput}
        />

        <View style={styles.photos}>
          {photos.map((photo, index) => (
            <View key={photo.uri} style={styles.photoWrap}>
              <Image source={{ uri: photo.uri }} style={styles.preview} contentFit="cover" />
              {publishing ? (
                <View style={[styles.progress, { backgroundColor: theme.background }]}>
                  <ThemedText type="smallBold" style={{ color: theme.brand }}>
                    {Math.round((progress[index] ?? 0) * 100)} %
                  </ThemedText>
                </View>
              ) : (
                <Pressable
                  onPress={() => setPhotos((current) => current.filter((_, i) => i !== index))}
                  style={[styles.removeImage, { backgroundColor: theme.background }]}>
                  <ThemedText type="smallBold" style={{ color: theme.brand }}>
                    ✕
                  </ThemedText>
                </Pressable>
              )}
            </View>
          ))}
        </View>
        {photos.length < MAX_PHOTOS && (
          <AppButton
            label={`📷 Ajouter des photos (${photos.length}/${MAX_PHOTOS})`}
            variant="secondary"
            disabled={publishing}
            onPress={pickImages}
            style={styles.photoButton}
          />
        )}

        <ThemedText type="smallBold" style={styles.tagTitle}>
          Passion concernée
        </ThemedText>
        <ThemedText type="small" themeColor="textSecondary">
          Par défaut, la box de votre dernier tuto terminé (ou de votre dernière box reçue).
        </ThemedText>
        <View style={styles.tags}>
          <Chip label="Automatique" selected={tagId === null} onPress={() => setTagId(null)} />
          {boxTags.map((box) => (
            <Chip
              key={box.id}
              label={box.name}
              emoji={boxThemes.find((t) => t.id === box.theme)?.emoji}
              selected={tagId === box.id}
              onPress={() => setTagId(box.id)}
            />
          ))}
        </View>

        {error && (
          <ThemedText type="small" style={{ color: theme.brand }}>
            {error}
          </ThemedText>
        )}

        <AppButton
          label={publishing ? 'Publication…' : 'Publier'}
          disabled={!title.trim() || !body.trim() || publishing}
          onPress={publish}
        />
      </View>
    </ScrollView>
    </DialogFrame>
  );
}

const styles = StyleSheet.create({
  scroll: {
    padding: Spacing.three,
    alignItems: 'center',
  },
  inner: {
    width: '100%',
    maxWidth: MaxContentWidth,
    gap: Spacing.three,
  },
  titleInput: {
    fontSize: 17,
    fontWeight: '600',
  },
  bodyInput: {
    minHeight: 120,
  },
  photos: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: Spacing.two,
  },
  photoWrap: {
    width: 96,
    height: 96,
  },
  preview: {
    width: 96,
    height: 96,
    borderRadius: Radius.lg,
  },
  removeImage: {
    position: 'absolute',
    top: Spacing.one,
    right: Spacing.one,
    width: 26,
    height: 26,
    borderRadius: Radius.full,
    alignItems: 'center',
    justifyContent: 'center',
  },
  progress: {
    position: 'absolute',
    bottom: Spacing.one,
    alignSelf: 'center',
    borderRadius: Radius.full,
    paddingHorizontal: Spacing.two,
  },
  photoButton: {
    alignSelf: 'flex-start',
  },
  tagTitle: {
    fontSize: 15,
  },
  tags: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: Spacing.two,
  },
});
