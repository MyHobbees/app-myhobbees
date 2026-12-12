import { useLocalSearchParams, useRouter } from 'expo-router';
import { useVideoPlayer, VideoView } from 'expo-video';
import { ArrowLeft, Check, Download } from 'lucide-react-native';
import { useCallback, useEffect, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';

import { CelebrationModal } from '@/components/celebration-modal';
import { RatingModal } from '@/components/rating-modal';
import { CatalogueError, CatalogueLoading, CatalogueLocked } from '@/components/catalogue-state';
import { ResponsiveColumns, SideColumn } from '@/components/responsive-columns';
import { Screen } from '@/components/screen';
import { ThemedText } from '@/components/themed-text';
import { AppButton } from '@/components/ui/app-button';
import { ProgressBar } from '@/components/ui/progress-bar';
import { Radius, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { ApiError } from '@/lib/api';
import { catalogueApi, findBoxPlan, formatDuration, type TutorialDetail } from '@/lib/catalogue';
import { getOfflineTutorial, offlineSupported } from '@/lib/offline-db';
import { themeById } from '@/lib/theme-style';
import { useCatalogueStore } from '@/stores/use-catalogue-store';
import { isDownloaded, useDownloadsStore } from '@/stores/use-downloads-store';
import { boxRating, tutorialProgress, useProgressionStore } from '@/stores/use-progression-store';

const EMPTY_STEPS: string[] = [];

export default function TutorialScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const router = useRouter();
  const theme = useTheme();
  const tutorialKey = id ?? '';
  const [tutorial, setTutorial] = useState<TutorialDetail | null>(null);
  const [failure, setFailure] = useState<ApiError | null>(null);
  const [loading, setLoading] = useState(true);
  const box = useCatalogueStore((s) => findBoxPlan(s.data, tutorial?.boxPlanId));

  const stepsDone = useProgressionStore((s) => s.stepsDone[tutorialKey] ?? EMPTY_STEPS);
  const offlineRecords = useDownloadsStore((s) => s.records);
  const downloadProgress = useDownloadsStore((s) => s.active[tutorialKey]);
  const downloadFailure = useDownloadsStore((s) => s.failures[tutorialKey]);
  const startDownload = useDownloadsStore((s) => s.start);
  const cancelDownload = useDownloadsStore((s) => s.cancel);
  const removeDownload = useDownloadsStore((s) => s.remove);
  const downloaded = isDownloaded(offlineRecords, tutorialKey);
  const [offlineMode, setOfflineMode] = useState(false);
  const completeStep = useProgressionStore((s) => s.completeStep);
  const celebration = useProgressionStore((s) => s.celebration);
  const dismissCelebration = useProgressionStore((s) => s.dismissCelebration);
  const hydrateSteps = useProgressionStore((s) => s.hydrateSteps);
  const rateBox = useProgressionStore((s) => s.rateBox);
  const localRating = useProgressionStore((s) => (box ? s.ratings[String(box.id)] : undefined));
  const alreadyRated = Boolean(boxRating(localRating, box));

  const [ratingVisible, setRatingVisible] = useState(false);
  const [stepError, setStepError] = useState<string | null>(null);

  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    let cancelled = false;
    catalogueApi
      .tutorial(tutorialKey)
      .then((detail) => {
        if (cancelled) return;
        setTutorial(detail);
        setOfflineMode(false);
        setFailure(null);
        setLoading(false);
        hydrateSteps(tutorialKey, detail.progress.completedStepIds.map(String));
        const catalogue = useCatalogueStore.getState();
        if (!catalogue.data && catalogue.status === 'idle') void catalogue.load();
      })
      .catch(async (error) => {
        if (cancelled) return;
        if (error instanceof ApiError && error.status === 0) {
          const stored = await getOfflineTutorial(tutorialKey).catch(() => undefined);
          if (cancelled) return;
          if (stored) {
            setOfflineMode(true);
            setTutorial(stored.detail);
            setFailure(null);
            setLoading(false);
            return;
          }
        }
        setFailure(error instanceof ApiError ? error : new ApiError(0, 'Chargement impossible'));
        setTutorial(null);
        setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [tutorialKey, attempt, hydrateSteps]);

  const retry = useCallback(() => {
    setLoading(true);
    setFailure(null);
    setAttempt((n) => n + 1);
  }, []);

  const [localVideoUrl, setLocalVideoUrl] = useState<string | null>(null);
  useEffect(() => {
    let url: string | null = null;
    let cancelled = false;
    if (offlineMode) {
      getOfflineTutorial(tutorialKey)
        .then((record) => {
          if (cancelled || !record) return;
          url = URL.createObjectURL(record.video);
          setLocalVideoUrl(url);
        })
        .catch(() => {});
    }
    return () => {
      cancelled = true;
      if (url) URL.revokeObjectURL(url);
      setLocalVideoUrl(null);
    };
  }, [offlineMode, downloaded, tutorialKey]);

  const videoSource = offlineMode ? localVideoUrl : (tutorial?.video?.url ?? null);
  const player = useVideoPlayer(videoSource, (p) => {
    p.loop = false;
  });

  if (loading && !tutorial) {
    return (
      <Screen withTabInset={false}>
        <CatalogueLoading />
      </Screen>
    );
  }

  if (failure?.status === 403) {
    return (
      <Screen withTabInset={false}>
        <CatalogueLocked />
      </Screen>
    );
  }

  if (failure?.status === 404) {
    return (
      <Screen withTabInset={false}>
        <ThemedText type="small" themeColor="textSecondary">
          Tutoriel introuvable.
        </ThemedText>
        <AppButton label="Retour" onPress={() => router.back()} />
      </Screen>
    );
  }

  if (!tutorial || failure) {
    return (
      <Screen withTabInset={false}>
        <CatalogueError message={failure?.message} onRetry={retry} />
      </Screen>
    );
  }

  const boxTheme = themeById(box?.theme ?? '');
  const progress = tutorialProgress({ [tutorialKey]: stepsDone }, tutorialKey);

  async function onCompleteStep(stepId: string) {
    setStepError(null);
    try {
      const result = await completeStep(tutorialKey, stepId);
      if (result?.tutorialCompleted) void useCatalogueStore.getState().load();
    } catch (error) {
      setStepError(error instanceof Error ? error.message : 'Erreur');
    }
  }

  function onCloseCelebration() {
    const completed = celebration?.tutorialCompleted;
    dismissCelebration();
    if (completed && !alreadyRated) {
      setTimeout(() => setRatingVisible(true), 350);
    }
  }

  return (
    <Screen withTabInset={false}>
      <ResponsiveColumns sideWidth={420}>
      <View style={styles.videoWrap}>
        {videoSource ? (
          <VideoView
            player={player}
            style={styles.video}
            nativeControls
            contentFit="cover"
            fullscreenOptions={{ enable: true }}
          />
        ) : (
          <View style={[styles.video, styles.noVideo]}>
            <ThemedText type="small" style={styles.noVideoText}>
              Vidéo bientôt disponible
            </ThemedText>
          </View>
        )}
        <Pressable
          onPress={() => router.back()}
          style={({ pressed }) => [styles.back, pressed && styles.pressed]}>
          <ArrowLeft size={19} color="#ffffff" />
        </Pressable>
      </View>

      <View style={styles.headerBlock}>
        <ThemedText type="small" style={{ color: theme.brand }}>
          {boxTheme.emoji} {box?.name ?? boxTheme.name}
        </ThemedText>
        <ThemedText type="subtitle" style={styles.title}>
          {tutorial.title}
        </ThemedText>
        <ThemedText type="small" themeColor="textSecondary">
          {tutorial.description ?? ''}
        </ThemedText>
        <View style={styles.metaRow}>
          {[formatDuration(tutorial.durationSec) ? `⏱ ${formatDuration(tutorial.durationSec)}` : null, `+${tutorial.xp} XP`]
            .filter((meta): meta is string => Boolean(meta))
            .map((meta) => (
            <View key={meta} style={[styles.metaChip, { backgroundColor: theme.backgroundElement }]}>
              <ThemedText type="small" themeColor="textSecondary" style={styles.metaText}>
                {meta}
              </ThemedText>
            </View>
          ))}
        </View>
      </View>

      {offlineSupported() && (
        <View style={[styles.downloadRow, { backgroundColor: theme.backgroundElement }]}>
          {downloaded ? (
            <>
              <Download size={18} color={theme.success} />
              <ThemedText type="small" style={{ color: theme.success, flex: 1 }}>
                Disponible hors ligne
              </ThemedText>
              <AppButton label="Supprimer" variant="ghost" small onPress={() => void removeDownload(tutorialKey)} />
            </>
          ) : downloadProgress !== undefined ? (
            <>
              <Download size={18} color={theme.textSecondary} />
              <View style={styles.downloadProgress}>
                <ThemedText type="small" themeColor="textSecondary">
                  Téléchargement… {Math.round(downloadProgress * 100)}%
                </ThemedText>
                <ProgressBar progress={downloadProgress} height={4} />
              </View>
              <AppButton label="Annuler" variant="ghost" small onPress={() => cancelDownload(tutorialKey)} />
            </>
          ) : (
            <>
              <Download size={18} color={theme.textSecondary} />
              <View style={styles.downloadProgress}>
                <ThemedText type="small" themeColor="textSecondary">
                  Regarder sans connexion
                </ThemedText>
                {downloadFailure ? (
                  <ThemedText type="small" style={{ color: theme.brandDeep }}>
                    {downloadFailure}
                  </ThemedText>
                ) : null}
              </View>
              <AppButton
                label="Télécharger"
                variant="secondary"
                small
                disabled={!tutorial.video || offlineMode}
                onPress={() => void startDownload(tutorialKey)}
              />
            </>
          )}
        </View>
      )}

      <SideColumn>
      <View style={styles.stepsBlock}>
        <View style={styles.stepsHeader}>
          <ThemedText type="smallBold" style={styles.stepsTitle}>
            Étapes ({stepsDone.length}/{tutorial.steps.length})
          </ThemedText>
          <View style={styles.stepsProgress}>
            <ProgressBar progress={progress} height={5} />
          </View>
        </View>

        {stepError && (
          <ThemedText type="small" style={{ color: theme.brandDeep }}>
            {stepError}
          </ThemedText>
        )}

        {tutorial.steps.map((step, index) => {
          const done = stepsDone.includes(String(step.id));
          return (
            <Pressable
              key={step.id}
              onPress={() => onCompleteStep(String(step.id))}
              style={({ pressed }) => [
                styles.step,
                { backgroundColor: theme.backgroundElement },
                done && { backgroundColor: theme.brandSoft },
                pressed && styles.pressed,
              ]}>
              <View
                style={[
                  styles.checkbox,
                  { borderColor: done ? theme.brand : theme.textSecondary },
                  done && { backgroundColor: theme.brand },
                ]}>
                {done && <Check size={14} color="#ffffff" strokeWidth={3} />}
              </View>
              <View style={styles.stepTexts}>
                <ThemedText type="smallBold" style={done ? { color: theme.brand } : undefined}>
                  {index + 1}. {step.title}
                </ThemedText>
                <ThemedText type="small" themeColor="textSecondary">
                  {step.description ?? ''}
                </ThemedText>
              </View>
            </Pressable>
          );
        })}
      </View>

      {tutorial.materials.length > 0 && (
        <View style={styles.stepsBlock}>
          <ThemedText type="smallBold" style={styles.stepsTitle}>
            Matériel
          </ThemedText>
          {tutorial.materials.map((material) => (
            <ThemedText key={material.id} type="small" themeColor="textSecondary">
              • {material.label}
            </ThemedText>
          ))}
        </View>
      )}
      </SideColumn>
      </ResponsiveColumns>

      <CelebrationModal celebration={celebration} onClose={onCloseCelebration} />

      <RatingModal
        visible={ratingVisible}
        boxTitle={box?.name ?? tutorial.title}
        onSubmit={(stars, comment) => (box ? rateBox(String(box.id), stars, comment) : Promise.resolve())}
        onClose={() => setRatingVisible(false)}
      />
    </Screen>
  );
}

const styles = StyleSheet.create({
  videoWrap: {
    borderRadius: Radius.lg,
    overflow: 'hidden',
  },
  noVideo: {
    alignItems: 'center',
    justifyContent: 'center',
  },
  noVideoText: {
    color: '#ffffff',
  },
  video: {
    width: '100%',
    aspectRatio: 16 / 9,
    backgroundColor: '#000000',
  },
  back: {
    position: 'absolute',
    top: Spacing.two,
    left: Spacing.two,
    width: 36,
    height: 36,
    borderRadius: Radius.full,
    backgroundColor: 'rgba(0,0,0,0.45)',
    alignItems: 'center',
    justifyContent: 'center',
  },
  pressed: {
    opacity: 0.75,
  },
  headerBlock: {
    gap: Spacing.two,
  },
  title: {
    fontSize: 24,
    lineHeight: 32,
  },
  metaRow: {
    flexDirection: 'row',
    gap: Spacing.two,
    marginTop: Spacing.one,
  },
  metaChip: {
    paddingVertical: 4,
    paddingHorizontal: Spacing.two,
    borderRadius: Radius.full,
  },
  metaText: {
    fontSize: 12,
  },
  downloadRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.two,
    borderRadius: Radius.lg,
    padding: Spacing.three,
  },
  downloadProgress: {
    flex: 1,
    gap: Spacing.one,
  },
  stepsBlock: {
    gap: Spacing.two,
  },
  stepsHeader: {
    gap: Spacing.two,
    marginBottom: Spacing.one,
  },
  stepsTitle: {
    fontSize: 18,
  },
  stepsProgress: {
    width: '100%',
  },
  step: {
    flexDirection: 'row',
    gap: Spacing.three,
    borderRadius: Radius.lg,
    padding: Spacing.three,
  },
  checkbox: {
    width: 24,
    height: 24,
    borderRadius: Radius.full,
    borderWidth: 2,
    alignItems: 'center',
    justifyContent: 'center',
    marginTop: 2,
  },
  stepTexts: {
    flex: 1,
    gap: 2,
  },
});
