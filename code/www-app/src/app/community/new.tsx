import { Image } from 'expo-image';
import * as ImagePicker from 'expo-image-picker';
import { Stack, useRouter } from 'expo-router';
import { ImagePlus, Info, X } from 'lucide-react-native';
import { useEffect, useState } from 'react';
import { KeyboardAvoidingView, Platform, Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { CText } from '@/components/community/c-text';
import { DialogShell } from '@/components/community/dialog-shell';
import { FilterChip } from '@/components/community/filter-chip';
import { FormField } from '@/components/community/form-field';
import { PillButton } from '@/components/community/pill-button';
import { TagBadge } from '@/components/community/tag-badge';
import { TopBar } from '@/components/community/top-bar';
import { CommunityButtonSize, CommunityColors, CommunityRadius } from '@/constants/community-style';
import { MaxContentWidth } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { tagLabel, tagToneFor } from '@/lib/community';
import { uploadForumImage } from '@/lib/forum-api';
import { gridItemWidth } from '@/lib/layout';
import { useForumStore } from '@/stores/use-forum-store';

const MAX_PHOTOS = 4;

export default function NewTopicScreen() {
  const router = useRouter();
  const desktop = useIsDesktop();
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
        <CText variant="smallStrong">
          Photos <CText variant="small">(jusqu’à {MAX_PHOTOS})</CText>
        </CText>
        <View style={[styles.grid, { gap }]} onLayout={(event) => setGridWidth(event.nativeEvent.layout.width)}>
          {photos.map((photo, index) => (
            <View key={photo.uri} style={{ width: tileSize || undefined, height: tileHeight }}>
              <Image source={{ uri: photo.uri }} style={[styles.tile, { height: tileHeight }]} contentFit="cover" />
              {publishing ? (
                <View style={styles.progress}>
                  <CText variant="captionStrong">{Math.round((progress[index] ?? 0) * 100)} %</CText>
                </View>
              ) : (
                <Pressable
                  accessibilityRole="button"
                  accessibilityLabel={`Retirer la photo ${index + 1}`}
                  onPress={() => setPhotos((current) => current.filter((_, i) => i !== index))}
                  style={styles.remove}>
                  <X size={16} color={CommunityColors.ink} />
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
              style={[styles.addTile, { width: tileSize || undefined, height: tileHeight }]}>
              <ImagePlus size={22} color={CommunityColors.ink} />
              <CText variant="caption">Ajouter</CText>
            </Pressable>
          )}
        </View>
      </View>

      <View style={styles.tagBox}>
        <Info size={20} color={CommunityColors.blue700} style={styles.tagIcon} />
        <View style={styles.tagContent}>
          <CText variant="small">
            {selectedTag
              ? 'Tag choisi pour ce sujet :'
              : 'Tag ajouté automatiquement selon ta dernière box (tuto terminé ou box reçue).'}
          </CText>
          <View style={styles.tagActions}>
            {selectedTag ? <TagBadge label={tagLabel(selectedTag.name)} tone={tagToneFor(selectedTag.theme)} /> : null}
            <Pressable accessibilityRole="button" hitSlop={8} onPress={() => setChoosingTag((open) => !open)}>
              <CText variant="captionStrong" color={CommunityColors.red700}>
                {choosingTag ? 'Fermer' : 'Changer'}
              </CText>
            </Pressable>
          </View>
          {choosingTag && (
            <View style={styles.tagChoices}>
              <FilterChip label="Automatique" selected={tagId === null} onPress={() => setTagId(null)} />
              {boxTags.map((box) => (
                <FilterChip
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
        <CText variant="small" color={CommunityColors.red700}>
          {error}
        </CText>
      )}
    </View>
  );

  const publishLabel = publishing ? 'Publication…' : 'Publier dans la ruche';

  if (desktop) {
    return (
      <DialogShell title="Nouveau sujet">
        {form}
        <View style={styles.desktopActions}>
          <PillButton label="Annuler" variant="outline" onPress={() => router.back()} />
          <PillButton label={publishLabel} disabled={!canPublish} onPress={publish} />
        </View>
      </DialogShell>
    );
  }

  return (
    <KeyboardAvoidingView style={styles.page} behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
      <Stack.Screen options={{ headerShown: false }} />
      <TopBar title="Nouveau sujet" titleSize="h5" close />
      <ScrollView contentContainerStyle={styles.scroll} keyboardShouldPersistTaps="handled">
        <View style={styles.inner}>{form}</View>
      </ScrollView>
      <View style={[styles.footer, { paddingBottom: Math.max(insets.bottom, 12) + 8 }]}>
        <PillButton
          label={publishLabel}
          disabled={!canPublish}
          onPress={publish}
          style={[CommunityButtonSize.large, styles.fullWidth]}
        />
      </View>
    </KeyboardAvoidingView>
  );
}

const styles = StyleSheet.create({
  page: {
    flex: 1,
    backgroundColor: CommunityColors.cream,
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
    borderRadius: CommunityRadius.input,
  },
  remove: {
    position: 'absolute',
    top: 4,
    right: 4,
    width: 28,
    height: 28,
    borderRadius: CommunityRadius.pill,
    backgroundColor: CommunityColors.white,
    alignItems: 'center',
    justifyContent: 'center',
  },
  progress: {
    position: 'absolute',
    bottom: 4,
    alignSelf: 'center',
    borderRadius: CommunityRadius.pill,
    paddingHorizontal: 8,
    paddingVertical: 2,
    backgroundColor: CommunityColors.white,
  },
  addTile: {
    borderRadius: CommunityRadius.input,
    borderWidth: 2,
    borderStyle: 'dashed',
    borderColor: CommunityColors.yellow700,
    backgroundColor: CommunityColors.yellow100,
    alignItems: 'center',
    justifyContent: 'center',
    gap: 4,
  },
  tagBox: {
    flexDirection: 'row',
    gap: 10,
    alignItems: 'flex-start',
    backgroundColor: CommunityColors.blue100,
    borderRadius: CommunityRadius.card,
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
    backgroundColor: CommunityColors.white,
    borderTopWidth: 1,
    borderTopColor: CommunityColors.pink100,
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
