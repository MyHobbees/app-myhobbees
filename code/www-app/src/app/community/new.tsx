import { Image } from 'expo-image';
import * as ImagePicker from 'expo-image-picker';
import { Stack, useRouter } from 'expo-router';
import { ImagePlus, Tag, X } from 'lucide-react-native';
import { useEffect, useState } from 'react';
import { KeyboardAvoidingView, Platform, Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { ThemedText } from '@/components/themed-text';
import { DialogShell } from '@/components/ui/dialog-shell';
import { Chip } from '@/components/ui/chip';
import { FormField } from '@/components/ui/form-field';
import { AppButton } from '@/components/ui/app-button';
import { Badge } from '@/components/ui/badge';
import { TopBar } from '@/components/ui/top-bar';
import { MaxContentWidth, Radius } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { useTheme } from '@/hooks/use-theme';
import { tagLabel, tagToneFor } from '@/lib/community';
import { uploadForumImage } from '@/lib/forum-api';
import { gridItemWidth } from '@/lib/layout';
import { useForumStore } from '@/stores/use-forum-store';

const MAX_PHOTOS = 4;

export default function NewTopicScreen() {
  const router = useRouter();
  const desktop = useIsDesktop();
  const theme = useTheme();
  const insets = useSafeAreaInsets();
  const createTopic = useForumStore((s) => s.createTopic);
  const boxTags = useForumStore((s) => s.boxTags);
  const loadBoxTags = useForumStore((s) => s.loadBoxTags);

  const [title, setTitle] = useState('');
  const [body, setBody] = useState('');
  const [photos, setPhotos] = useState<ImagePicker.ImagePickerAsset[]>([]);
  const [progress, setProgress] = useState<number[]>([]);
  const [tagId, setTagId] = useState<number | null>(null);
  const [choosingTag, setChoosingTag] = useState(false);
  const [publishing, setPublishing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [gridWidth, setGridWidth] = useState(0);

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

  const canPublish = !!title.trim() && !!body.trim() && !publishing;
  const columns = desktop ? 4 : 3;
  const gap = desktop ? 10 : 8;
  const tileSize = gridItemWidth(gridWidth, columns, gap);
  const tileHeight = desktop ? tileSize : 100;
  const selectedTag = boxTags.find((box) => box.id === tagId);

  const form = (
    <View style={styles.form}>
      <FormField label="Titre" value={title} onChangeText={setTitle} placeholder="Titre de ton sujet" maxLength={120} />
      <FormField
        label="Ton message"
        value={body}
        onChangeText={setBody}
        placeholder="Raconte ton projet, ta question ou ta réussite…"
        multiline
        maxLength={5000}
      />

      <View style={styles.photosBlock}>
        <ThemedText type="smallBold">
          Photos <ThemedText type="small">(jusqu’à {MAX_PHOTOS})</ThemedText>
        </ThemedText>
        <View style={[styles.grid, { gap }]} onLayout={(event) => setGridWidth(event.nativeEvent.layout.width)}>
          {photos.map((photo, index) => (
            <View key={photo.uri} style={{ width: tileSize || undefined, height: tileHeight }}>
              <Image source={{ uri: photo.uri }} style={[styles.tile, { height: tileHeight }]} contentFit="cover" />
              {publishing ? (
                <View style={[styles.progress, { backgroundColor: theme.backgroundElement }]}>
                  <ThemedText type="captionBold">{Math.round((progress[index] ?? 0) * 100)} %</ThemedText>
                </View>
              ) : (
                <Pressable
                  accessibilityRole="button"
                  accessibilityLabel={`Retirer la photo ${index + 1}`}
                  onPress={() => setPhotos((current) => current.filter((_, i) => i !== index))}
                  style={[styles.remove, { backgroundColor: theme.backgroundElement }]}>
                  <X size={16} color={theme.text} />
                </Pressable>
              )}
            </View>
          ))}
          {photos.length < MAX_PHOTOS && (
            <Pressable
              accessibilityRole="button"
              accessibilityLabel="Ajouter des photos"
              disabled={publishing}
              onPress={pickImages}
              style={[
                styles.addTile,
                { width: tileSize || undefined, height: tileHeight, backgroundColor: theme.surfaceYellow, borderColor: theme.warning },
              ]}>
              <ImagePlus size={22} color={theme.text} />
              <ThemedText type="caption">Ajouter</ThemedText>
            </Pressable>
          )}
        </View>
      </View>

      <View style={[styles.tagBox, { backgroundColor: theme.surfaceBlue }]}>
        <Tag size={20} color={theme.onSurfaceBlue} style={styles.tagIcon} />
        <View style={styles.tagContent}>
          <ThemedText type="small">
            {selectedTag
              ? 'Tag choisi pour ce sujet :'
              : 'Tag ajouté automatiquement selon ta dernière box (tuto terminé ou box reçue).'}
          </ThemedText>
          <View style={styles.tagActions}>
            {selectedTag ? <Badge label={tagLabel(selectedTag.name)} tone={tagToneFor(selectedTag.theme)} /> : null}
            <Pressable accessibilityRole="button" hitSlop={8} onPress={() => setChoosingTag((open) => !open)}>
              <ThemedText type="captionBold" color={theme.brandDeep}>
                {choosingTag ? 'Fermer' : 'Changer'}
              </ThemedText>
            </Pressable>
          </View>
          {choosingTag && (
            <View style={styles.tagChoices}>
              <Chip label="Automatique" selected={tagId === null} onPress={() => setTagId(null)} />
              {boxTags.map((box) => (
                <Chip
                  key={box.id}
                  label={tagLabel(box.name)}
                  selected={tagId === box.id}
                  onPress={() => setTagId(box.id)}
                />
              ))}
            </View>
          )}
        </View>
      </View>

      {error && (
        <ThemedText type="small" color={theme.brandDeep}>
          {error}
        </ThemedText>
      )}
    </View>
  );

  const publishLabel = publishing ? 'Publication…' : 'Publier dans la ruche';

  if (desktop) {
    return (
      <DialogShell title="Nouveau sujet">
        {form}
        <View style={styles.desktopActions}>
          <AppButton label="Annuler" variant="outline" onPress={() => router.back()} />
          <AppButton label={publishLabel} disabled={!canPublish} onPress={publish} />
        </View>
      </DialogShell>
    );
  }

  return (
    <KeyboardAvoidingView style={[styles.page, { backgroundColor: theme.background }]} behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
      <Stack.Screen options={{ headerShown: false }} />
      <TopBar title="Nouveau sujet" titleSize="h5" close />
      <ScrollView contentContainerStyle={styles.scroll} keyboardShouldPersistTaps="handled">
        <View style={styles.inner}>{form}</View>
      </ScrollView>
      <View
        style={[
          styles.footer,
          { backgroundColor: theme.backgroundElement, borderTopColor: theme.hairline, paddingBottom: Math.max(insets.bottom, 12) + 8 },
        ]}>
        <AppButton
          label={publishLabel}
          disabled={!canPublish}
          onPress={publish}
          size="lg"
          style={styles.fullWidth}
        />
      </View>
    </KeyboardAvoidingView>
  );
}

const styles = StyleSheet.create({
  page: {
    flex: 1,
  },
  scroll: {
    paddingHorizontal: 20,
    paddingTop: 4,
    paddingBottom: 24,
    alignItems: 'center',
  },
  inner: {
    width: '100%',
    maxWidth: MaxContentWidth,
  },
  form: {
    gap: 16,
  },
  photosBlock: {
    gap: 8,
  },
  grid: {
    flexDirection: 'row',
    flexWrap: 'wrap',
  },
  tile: {
    width: '100%',
    borderRadius: Radius.md,
  },
  remove: {
    position: 'absolute',
    top: 4,
    right: 4,
    width: 28,
    height: 28,
    borderRadius: Radius.full,
    alignItems: 'center',
    justifyContent: 'center',
  },
  progress: {
    position: 'absolute',
    bottom: 4,
    alignSelf: 'center',
    borderRadius: Radius.full,
    paddingHorizontal: 8,
    paddingVertical: 2,
  },
  addTile: {
    borderRadius: Radius.md,
    borderWidth: 2,
    borderStyle: 'dashed',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 4,
  },
  tagBox: {
    flexDirection: 'row',
    gap: 10,
    alignItems: 'flex-start',
    borderRadius: Radius.card,
    paddingVertical: 12,
    paddingHorizontal: 14,
  },
  tagIcon: {
    marginTop: 1,
  },
  tagContent: {
    flex: 1,
    gap: 6,
  },
  tagActions: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
  },
  tagChoices: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 8,
    marginTop: 4,
  },
  footer: {
    paddingHorizontal: 20,
    paddingTop: 12,
    borderTopWidth: 1,
  },
  fullWidth: {
    alignSelf: 'stretch',
  },
  desktopActions: {
    flexDirection: 'row',
    justifyContent: 'flex-end',
    gap: 10,
  },
});
