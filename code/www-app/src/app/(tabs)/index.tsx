import { useRouter } from 'expo-router';
import { Flame } from 'lucide-react-native';
import { useEffect } from 'react';
import { FlatList, Pressable, StyleSheet, Text, View } from 'react-native';
import Animated, { FadeInDown } from 'react-native-reanimated';

import { CatalogueError, CatalogueLoading, CatalogueLocked } from '@/components/catalogue-state';
import { NextBoxCard } from '@/components/next-box-card';
import { PushOptInBanner } from '@/components/push-opt-in';
import { ScreenHeader } from '@/components/screen-header';
import { ResponsiveGrid } from '@/components/responsive-grid';
import { ResponsiveColumns, SideColumn } from '@/components/responsive-columns';
import { Screen } from '@/components/screen';
import { ThemedText } from '@/components/themed-text';
import { TutorialCard } from '@/components/tutorial-card';
import { BadgeMedal } from '@/components/ui/badge-medal';
import { GradientCard } from '@/components/ui/gradient-card';
import { ProgressBar } from '@/components/ui/progress-bar';
import { ProgressRing } from '@/components/ui/progress-ring';
import { SectionHeader } from '@/components/ui/section-header';
import { Fonts, Radius, Spacing } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { useTheme } from '@/hooks/use-theme';
import { findTutorial, tutorialsOfBox } from '@/lib/catalogue';
import { themeById } from '@/lib/theme-style';
import { useCatalogue } from '@/stores/use-catalogue-store';
import { useProfileStore } from '@/stores/use-profile-store';
import { boxCompletion, tutorialProgress, useProgressionStore } from '@/stores/use-progression-store';

export default function HomeScreen() {
  const router = useRouter();
  const theme = useTheme();
  const desktop = useIsDesktop();
  const firstName = useProfileStore((s) => s.firstName);
  const progress = useProgressionStore((s) => s.progress);
  const refresh = useProgressionStore((s) => s.refresh);
  const stepsDone = useProgressionStore((s) => s.stepsDone);
  const lastTutorialId = useProgressionStore((s) => s.lastTutorialId);

  const { data, status, error, load } = useCatalogue();

  useEffect(() => {
    refresh();
  }, [refresh]);

  const xp = progress?.points ?? 0;
  const streakDays = progress?.streak ?? 0;
  const inProgressIds = (data?.tutorials ?? [])
    .filter((t) => t.status === 'in_progress' || tutorialProgress(stepsDone, String(t.id)) > 0)
    .filter((t) => tutorialProgress(stepsDone, String(t.id)) < 1)
    .map((t) => String(t.id));
  const resumeId = lastTutorialId && inProgressIds.includes(lastTutorialId) ? lastTutorialId : inProgressIds[0];
  const resumeTutorial = resumeId ? findTutorial(data, resumeId) : undefined;
  const latestBadges = (progress?.badges ?? [])
    .filter((b) => b.unlocked)
    .sort((a, b) => (b.unlockedAt ?? '').localeCompare(a.unlockedAt ?? ''))
    .slice(0, 3);

  const boxPlans = data?.boxPlans ?? [];
  const boxProgress = (id: number) => boxCompletion(stepsDone, id);
  const currentBox = boxPlans.find((b) => boxProgress(b.id) < 1) ?? boxPlans[0];
  const pastBoxes = boxPlans.filter((b) => b.id !== currentBox?.id && boxProgress(b.id) > 0);
  const currentTheme = currentBox ? themeById(currentBox.theme) : null;
  const currentTutorials = currentBox ? tutorialsOfBox(data, currentBox.id) : [];
  const completion = currentBox ? boxProgress(currentBox.id) : 0;

  return (
    <Screen>
      <ScreenHeader title={`Bonjour, ${firstName} 👋`} subtitle="Prête pour votre passion du mois ?" />

      <ResponsiveColumns>
      <SideColumn>
      <Animated.View entering={FadeInDown.duration(400)}>
        <GradientCard>
          <View style={styles.gamificationRow}>
            <View style={styles.gamificationLeft}>
              <ThemedText type="smallBold" style={styles.onPrimaryMuted}>
                Niveau {progress?.level ?? 1}
              </ThemedText>
              <ThemedText type="subtitle" style={[styles.onPrimary, styles.rounded]}>
                {xp} XP
              </ThemedText>
              <ProgressBar
                progress={progress ? progress.xpIntoLevel / (progress.xpIntoLevel + progress.xpToNextLevel) : 0}
                color="#6D4D2E"
                trackColor="rgba(109,77,46,0.18)"
              />
              <View style={styles.streakRow}>
                <Flame size={15} color="rgba(109,77,46,0.8)" />
                <ThemedText type="small" style={styles.onPrimaryMuted}>
                  {streakDays} jours d’affilée
                </ThemedText>
              </View>
              <View style={styles.weekRow}>
                {(progress?.weeklyActivity ?? []).map((day) => (
                  <View key={day.date} style={[styles.weekDot, day.active && styles.weekDotActive]} />
                ))}
              </View>
            </View>
            <ProgressRing
              progress={completion}
              size={84}
              color="#6D4D2E"
              trackColor="rgba(109,77,46,0.18)">
              <ThemedText type="smallBold" style={[styles.onPrimary, styles.rounded]}>
                {Math.round(completion * 100)}%
              </ThemedText>
              <ThemedText type="small" style={[styles.onPrimaryMuted, styles.ringLabel]}>
                box
              </ThemedText>
            </ProgressRing>
          </View>
        </GradientCard>
      </Animated.View>
      </SideColumn>

      <NextBoxCard />

      <PushOptInBanner />

      {!data ? (
        status === 'error' ? <CatalogueError message={error} onRetry={load} /> : <CatalogueLoading />
      ) : data.locked ? (
        <CatalogueLocked />
      ) : (
        currentBox &&
        currentTheme && (
          <>
            {resumeTutorial && (
              <Animated.View entering={FadeInDown.delay(40).duration(400)}>
                <SectionHeader title="Reprendre" />
                <TutorialCard tutorial={resumeTutorial} />
              </Animated.View>
            )}

            <SideColumn>
            <Animated.View entering={FadeInDown.delay(80).duration(400)}>
              <SectionHeader title="Ma box du moment" />
              <GradientCard colors={currentTheme.gradient} onPress={() => router.push(`/box/${currentBox.id}`)}>
                <View style={styles.boxRow}>
                  <Text style={styles.boxEmoji}>{currentTheme.emoji}</Text>
                  <View style={styles.boxTexts}>
                    <ThemedText type="small" style={styles.onGradientMuted}>
                      {currentTheme.name} · Niveau {currentBox.level}
                    </ThemedText>
                    <ThemedText type="smallBold" style={[styles.onGradient, styles.boxTitle]}>
                      {currentBox.name}
                    </ThemedText>
                    <ThemedText type="small" style={styles.onGradientMuted}>
                      {currentTutorials.length} tutoriels · Voir la box →
                    </ThemedText>
                  </View>
                </View>
              </GradientCard>
            </Animated.View>
            </SideColumn>

            <Animated.View entering={FadeInDown.delay(160).duration(400)}>
              <SectionHeader title="Continuer un tutoriel" actionLabel="Tout voir" onAction={() => router.push('/tutos')} />
              {desktop ? (
                <ResponsiveGrid>
                  {currentTutorials.map((t) => (
                    <TutorialCard key={t.id} tutorial={t} wide />
                  ))}
                </ResponsiveGrid>
              ) : (
              <FlatList
                horizontal
                showsHorizontalScrollIndicator={false}
                data={currentTutorials}
                keyExtractor={(t) => String(t.id)}
                contentContainerStyle={styles.tutorialList}
                renderItem={({ item }) => <TutorialCard tutorial={item} />}
              />
              )}
            </Animated.View>
          </>
        )
      )}

      <SideColumn>
      <Animated.View entering={FadeInDown.delay(320).duration(400)}>
        <SectionHeader title="Mes badges" actionLabel="Tout voir" onAction={() => router.push('/profil')} />
        <View style={styles.badgeRow}>
          {latestBadges.length === 0 && (
            <ThemedText type="small" themeColor="textSecondary">
              Terminez un tutoriel pour débloquer votre premier badge.
            </ThemedText>
          )}
          {latestBadges.map((badge) => (
            <BadgeMedal key={badge.id} badgeId={badge.id} title={badge.title} unlocked />
          ))}
        </View>
      </Animated.View>
      </SideColumn>

      <Animated.View entering={FadeInDown.delay(400).duration(400)}>
        <SectionHeader title="Mon parcours" />
        <View style={styles.timeline}>
          {pastBoxes.map((box) => {
            const boxTheme = themeById(box.theme);
            const done = boxProgress(box.id);
            return (
              <Pressable
                key={box.id}
                onPress={() => router.push(`/box/${box.id}`)}
                style={({ pressed }) => [
                  styles.timelineItem,
                  { backgroundColor: theme.backgroundElement },
                  pressed && styles.pressed,
                ]}>
                <View style={[styles.timelineEmoji, { backgroundColor: theme.brandSoft }]}>
                  <Text style={styles.timelineEmojiText}>{boxTheme.emoji}</Text>
                </View>
                <View style={styles.boxTexts}>
                  <ThemedText type="smallBold">{box.name}</ThemedText>
                  <ThemedText type="small" themeColor="textSecondary">
                    {boxTheme.name} · Niveau {box.level}
                  </ThemedText>
                </View>
                <ThemedText type="smallBold" style={{ color: done >= 1 ? theme.success : theme.textSecondary }}>
                  {done >= 1 ? '✓' : `${Math.round(done * 100)}%`}
                </ThemedText>
              </Pressable>
            );
          })}
        </View>
      </Animated.View>
      </ResponsiveColumns>
    </Screen>
  );
}

const styles = StyleSheet.create({
  gamificationRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.four,
  },
  streakRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.one,
  },
  weekRow: {
    flexDirection: 'row',
    gap: Spacing.one,
  },
  weekDot: {
    width: 14,
    height: 14,
    borderRadius: Radius.full,
    backgroundColor: 'rgba(109,77,46,0.18)',
  },
  weekDotActive: {
    backgroundColor: '#6D4D2E',
  },
  gamificationLeft: {
    flex: 1,
    gap: Spacing.two,
  },
  onGradient: {
    color: '#ffffff',
  },
  onGradientMuted: {
    color: 'rgba(255,255,255,0.85)',
  },
  onPrimary: {
    color: '#6D4D2E',
  },
  onPrimaryMuted: {
    color: 'rgba(109,77,46,0.8)',
  },
  rounded: {
    fontFamily: Fonts.rounded,
  },
  ringLabel: {
    fontSize: 11,
    lineHeight: 13,
  },
  boxRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.three,
  },
  boxEmoji: {
    fontSize: 52,
  },
  boxTexts: {
    flex: 1,
    gap: 2,
  },
  boxTitle: {
    fontSize: 19,
    lineHeight: 24,
  },
  tutorialList: {
    gap: Spacing.three,
  },
  nextBox: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.three,
    borderRadius: Radius.lg,
    padding: Spacing.three,
  },
  nextEmoji: {
    fontSize: 36,
  },
  badgeRow: {
    flexDirection: 'row',
    gap: Spacing.two,
  },
  timeline: {
    gap: Spacing.two,
  },
  timelineItem: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.three,
    borderRadius: Radius.lg,
    padding: Spacing.three,
  },
  timelineEmoji: {
    width: 44,
    height: 44,
    borderRadius: Radius.full,
    alignItems: 'center',
    justifyContent: 'center',
  },
  timelineEmojiText: {
    fontSize: 22,
  },
  pressed: {
    opacity: 0.8,
  },
});
