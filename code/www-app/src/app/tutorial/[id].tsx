import { useLocalSearchParams, useRouter } from 'expo-router';
import { useVideoPlayer, VideoView } from 'expo-video';
import { ArrowLeft, Check, Download, MessageCircle, Trash2, X } from 'lucide-react-native';
import { useCallback, useEffect, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';

import { CelebrationModal } from '@/components/celebration-modal';
import { RatingModal } from '@/components/rating-modal';
import { CatalogueError, CatalogueLoading, CatalogueLocked } from '@/components/catalogue-state';
import { ResponsiveColumns, SideColumn } from '@/components/responsive-columns';
import { Screen } from '@/components/screen';
import { ThemedText } from '@/components/themed-text';
import { AppButton } from '@/components/ui/app-button';
import { Badge } from '@/components/ui/badge';
import { Card } from '@/components/ui/card';
import { IconButton } from '@/components/ui/icon-button';
import { ProgressBar } from '@/components/ui/progress-bar';
import { Palette, Radius, Spacing } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { useTheme } from '@/hooks/use-theme';
import { ApiError } from '@/lib/api';
import { catalogueApi, findBoxPlan, formatDuration, tutorialsOfBox, type TutorialDetail } from '@/lib/catalogue';
import { percent } from '@/lib/format';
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
  const desktop = useIsDesktop();
  const catalogueData = useCatalogueStore((s) => s.data);
  const allStepsDone = useProgressionStore((s) => s.stepsDone);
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
  const [ratingBoxCompleted, setRatingBoxCompleted] = useState(false);
  const [ratingRewards, setRatingRewards] = useState<{ xp: number; badges: string[] }>({ xp: 0, badges: [] });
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
  const videoPlayer = useVideoPlayer(videoSource, (p) => {
    p.loop = false;
  });

  if (loading && !tutorial) {
    return (
      <Screen withTabInset={false} topNav>
        <CatalogueLoading />
      </Screen>
    );
  }

  if (failure?.status === 403) {
    return (
      <Screen withTabInset={false} topNav>
        <CatalogueLocked />
      </Screen>
    );
  }

  if (failure?.status === 404) {
    return (
      <Screen withTabInset={false} topNav>
        <ThemedText type="small" themeColor="textSecondary">
          Tutoriel introuvable.
        </ThemedText>
        <AppButton label="Retour" onPress={() => router.back()} />
      </Screen>
    );
  }

  if (!tutorial || failure) {
    return (
      <Screen withTabInset={false} topNav>
        <CatalogueError message={failure?.message} onRetry={retry} />
      </Screen>
    );
  }

  const boxTheme = themeById(box?.theme ?? '');
  const progress = tutorialProgress({ [tutorialKey]: stepsDone }, tutorialKey);
  const boxTutorials = tutorialsOfBox(catalogueData, tutorial.boxPlanId);
  const position = Math.max(1, boxTutorials.findIndex((t) => t.id === tutorial.id) + 1);
  const firstOpenStep = tutorial.steps.find((step) => !stepsDone.includes(String(step.id)));
  const boxDone = boxTutorials.filter((t) => t.id !== tutorial.id && tutorialProgress(allStepsDone, String(t.id)) >= 1).length;
  const finalStep = stepsDone.length === tutorial.steps.length - 1 && boxDone === Math.max(boxTutorials.length - 1, 0);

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
    setRatingBoxCompleted(Boolean(celebration?.boxCompleted));
    setRatingRewards({ xp: celebration?.xpGained ?? 0, badges: celebration?.newBadges.map((badge) => badge.title) ?? [] });
    dismissCelebration();
    if (completed && !alreadyRated) {
      setTimeout(() => setRatingVisible(true), 350);
    }
  }

  const topBar = (
    <View style={styles.topBar}>
      {!desktop && <IconButton icon={ArrowLeft} label="Retour" tone="white" onPress={() => router.back()} />}
      {desktop ? (
        <View style={styles.breadcrumb}>
          <Pressable accessibilityRole="link" onPress={() => router.push('/tutos')}>
            <ThemedText type="small" style={{ color: theme.brandDeep }}>
              Tutos
            </ThemedText>
          </Pressable>
          <ThemedText type="small">/</ThemedText>
          <ThemedText type="small" style={{ color: theme.brandDeep }}>
            {box?.name ?? boxTheme.name}
          </ThemedText>
          <ThemedText type="small">/</ThemedText>
          <ThemedText type="smallBold" numberOfLines={1} style={styles.breadcrumbCurrent}>
            {tutorial.title}
          </ThemedText>
        </View>
      ) : (
        <>
          <ThemedText type="smallBold" style={styles.topTitle} numberOfLines={1}>
            {box?.name ?? boxTheme.name}
          </ThemedText>
          {boxTutorials.length > 0 && <Badge label={`Tuto ${position} sur ${boxTutorials.length}`} tone="blue" />}
        </>
      )}
    </View>
  );

  const player = (
    <View style={[styles.videoWrap, desktop && styles.videoWrapDesktop]}>
      {videoSource ? (
        <VideoView
          player={videoPlayer}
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
    </View>
  );

  const duration = formatDuration(tutorial.durationSec);
  const intro = (
    <View style={[styles.intro, desktop && styles.introDesktop]}>
      <ThemedText type={desktop ? 'h2' : 'h4'} accessibilityRole="header">
        {tutorial.title}
      </ThemedText>
      {tutorial.description || duration ? (
        <ThemedText type={desktop ? 'default' : 'small'}>
          {[tutorial.description, duration].filter(Boolean).join(' · ')}
        </ThemedText>
      ) : null}
    </View>
  );

  const actions = (
    <View style={styles.actions}>
      {offlineSupported() &&
        (downloaded ? (
          <AppButton
            label="Retirer le téléchargement"
            variant="outline"
            icon={Trash2}
            onPress={() => void removeDownload(tutorialKey)}
            style={!desktop && styles.flex}
          />
        ) : downloadProgress !== undefined ? (
          <AppButton
            label={`Annuler · ${percent(downloadProgress)} %`}
            variant="outline"
            icon={X}
            onPress={() => cancelDownload(tutorialKey)}
            style={!desktop && styles.flex}
          />
        ) : (
          <AppButton
            label="Télécharger"
            variant="outline"
            icon={Download}
            disabled={!tutorial.video || offlineMode}
            onPress={() => void startDownload(tutorialKey)}
            style={!desktop && styles.flex}
          />
        ))}
      <AppButton
        label="Demander à la ruche"
        variant="secondary"
        icon={MessageCircle}
        onPress={() => router.push('/community/new')}
        style={!desktop && styles.flex}
      />
    </View>
  );

  const downloadStatus = (
    <>
      {downloadProgress !== undefined && <ProgressBar progress={downloadProgress} height={6} color={Palette.blue700} trackColor={theme.surfaceBlue} />}
      {downloaded && (
        <ThemedText type="captionBold" style={{ color: theme.success }}>
          Disponible hors ligne
        </ThemedText>
      )}
      {downloadFailure ? (
        <ThemedText type="small" style={{ color: theme.brandDeep }}>
          {downloadFailure}
        </ThemedText>
      ) : null}
    </>
  );

  const materials = tutorial.materials.length > 0 && (
    <View style={styles.materials}>
      <ThemedText type="smallBold">Dans ta box :</ThemedText>
      {tutorial.materials.map((material) => (
        <Badge key={material.id} label={material.label} tone="blue" />
      ))}
    </View>
  );

  const stepsCard = (
    <Card radius={desktop ? Radius.xl : Radius.card} padding={desktop ? 20 : 14} style={styles.stepsCard}>
      <View style={styles.stepsHeader}>
        <ThemedText type="h5">Étapes du tuto</ThemedText>
        <ThemedText type="small">
          {stepsDone.length} / {tutorial.steps.length}
        </ThemedText>
      </View>
      <ProgressBar progress={progress} height={8} trackColor={theme.surfacePink} />
      {stepError && (
        <ThemedText type="small" style={{ color: theme.brandDeep }}>
          {stepError}
        </ThemedText>
      )}
      {firstOpenStep && (
        <AppButton
          label={finalStep ? 'Valider l’étape finale' : 'Valider l’étape'}
          onPress={() => onCompleteStep(String(firstOpenStep.id))}
        />
      )}
      <View>
        {tutorial.steps.map((step, index) => {
          const done = stepsDone.includes(String(step.id));
          const current = firstOpenStep?.id === step.id;
          return (
            <Pressable
              key={step.id}
              accessibilityRole="checkbox"
              accessibilityState={{ checked: done }}
              onPress={() => onCompleteStep(String(step.id))}
              style={({ pressed }) => [
                styles.stepRow,
                current && { backgroundColor: theme.surfaceYellow },
                pressed && styles.pressed,
              ]}>
              <View
                style={[
                  styles.stepDot,
                  { backgroundColor: done ? theme.successSoft : current ? theme.primary : theme.background },
                ]}>
                {done ? (
                  <Check size={14} color={theme.text} strokeWidth={3} />
                ) : (
                  <ThemedText type="caption">{index + 1}</ThemedText>
                )}
              </View>
              <View style={styles.stepTexts}>
                <ThemedText type={current ? 'smallBold' : 'small'}>
                  {index + 1}. {step.title}
                </ThemedText>
                {step.description ? <ThemedText type="caption">{step.description}</ThemedText> : null}
              </View>
              {current && <ThemedText type="caption">En cours</ThemedText>}
            </Pressable>
          );
        })}
      </View>
    </Card>
  );

  const boxCard = boxTutorials.length > 1 && (
    <Card radius={desktop ? Radius.xl : Radius.card} padding={desktop ? 20 : 14} style={styles.stepsCard}>
      <View style={styles.stepsHeader}>
        <ThemedText type="h5">{box?.name ?? boxTheme.name}</ThemedText>
        <ThemedText type="small">
          {boxDone + (progress >= 1 ? 1 : 0)} / {boxTutorials.length}
        </ThemedText>
      </View>
      <ProgressBar
        progress={(boxDone + (progress >= 1 ? 1 : 0)) / boxTutorials.length}
        height={8}
        trackColor={theme.surfacePink}
      />
      <View>
        {boxTutorials.map((t, index) => {
          const current = t.id === tutorial.id;
          const done = current ? progress >= 1 : tutorialProgress(allStepsDone, String(t.id)) >= 1;
          return (
            <Pressable
              key={t.id}
              accessibilityRole="link"
              disabled={current}
              onPress={() => router.replace(`/tutorial/${t.id}`)}
              style={({ pressed }) => [
                styles.stepRow,
                current && { backgroundColor: theme.surfaceYellow },
                pressed && styles.pressed,
              ]}>
              <View
                style={[
                  styles.stepDot,
                  { backgroundColor: done ? theme.successSoft : current ? theme.primary : theme.background },
                ]}>
                {done ? (
                  <Check size={14} color={theme.text} strokeWidth={3} />
                ) : (
                  <ThemedText type="caption">{index + 1}</ThemedText>
                )}
              </View>
              <ThemedText type={current ? 'smallBold' : 'small'} style={styles.stepTexts} numberOfLines={2}>
                {index + 1}. {t.title}
              </ThemedText>
              <ThemedText type="caption">{current ? 'En cours' : formatDuration(t.durationSec)}</ThemedText>
            </Pressable>
          );
        })}
      </View>
    </Card>
  );

  return (
    <Screen withTabInset={false} topNav>
      {topBar}
      <ResponsiveColumns sideWidth={360}>
        <View style={styles.main}>
          {player}
          {desktop ? (
            <View style={styles.introRow}>
              {intro}
              {actions}
            </View>
          ) : (
            <>
              {intro}
              {actions}
            </>
          )}
          {downloadStatus}
          {materials}
        </View>
        <SideColumn>
          {stepsCard}
          {boxCard}
        </SideColumn>
      </ResponsiveColumns>

      <CelebrationModal celebration={celebration} onClose={onCloseCelebration} />

      <RatingModal
        visible={ratingVisible}
        boxTitle={box?.name ?? tutorial.title}
        boxCompleted={ratingBoxCompleted}
        rewards={ratingRewards}
        onSubmit={(stars, comment) => (box ? rateBox(String(box.id), stars, comment) : Promise.resolve())}
        onClose={() => setRatingVisible(false)}
      />
    </Screen>
  );
}

const styles = StyleSheet.create({
  topBar: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.two,
  },
  topTitle: {
    flex: 1,
  },
  breadcrumb: {
    flex: 1,
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.two,
  },
  breadcrumbCurrent: {
    flexShrink: 1,
  },
  main: {
    minWidth: 0,
    gap: 14,
  },
  videoWrap: {
    borderRadius: Radius.lg,
    overflow: 'hidden',
    backgroundColor: Palette.brown700,
  },
  videoWrapDesktop: {
    borderRadius: Radius.xl,
  },
  video: {
    width: '100%',
    aspectRatio: 16 / 9,
    backgroundColor: Palette.brown500,
  },
  noVideo: {
    alignItems: 'center',
    justifyContent: 'center',
  },
  noVideoText: {
    color: Palette.white,
  },
  intro: {
    flexShrink: 1,
    gap: 4,
  },
  introDesktop: {
    flexBasis: 360,
    flexGrow: 1,
  },
  introRow: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    alignItems: 'flex-start',
    justifyContent: 'space-between',
    gap: Spacing.three,
  },
  actions: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: Spacing.two,
  },
  flex: {
    flex: 1,
  },
  materials: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    alignItems: 'center',
    gap: 6,
  },
  stepsCard: {
    gap: 12,
  },
  stepsHeader: {
    flexDirection: 'row',
    alignItems: 'baseline',
    justifyContent: 'space-between',
  },
  stepRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    paddingVertical: 8,
    paddingHorizontal: 10,
    borderRadius: Radius.md,
  },
  stepDot: {
    width: 24,
    height: 24,
    borderRadius: Radius.full,
    alignItems: 'center',
    justifyContent: 'center',
  },
  stepTexts: {
    flex: 1,
    gap: 2,
  },
  pressed: {
    opacity: 0.75,
  },
});
