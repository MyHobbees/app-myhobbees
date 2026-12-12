import { useRouter } from 'expo-router';
import { FlatList, Pressable, StyleSheet, Text, View } from 'react-native';
import Animated, { FadeInDown } from 'react-native-reanimated';

import { CatalogueError, CatalogueLoading, CatalogueLocked } from '@/components/catalogue-state';
import { ScreenHeader } from '@/components/screen-header';
import { Screen } from '@/components/screen';
import { ThemedText } from '@/components/themed-text';
import { TutorialCard } from '@/components/tutorial-card';
import { BadgeMedal } from '@/components/ui/badge-medal';
import { GradientCard } from '@/components/ui/gradient-card';
import { ProgressBar } from '@/components/ui/progress-bar';
import { ProgressRing } from '@/components/ui/progress-ring';
import { SectionHeader } from '@/components/ui/section-header';
import { Fonts, Radius, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { tutorialsOfBox } from '@/lib/catalogue';
import { badges, LEVEL_STEP } from '@/lib/mock/gamification';
import { themeById } from '@/lib/theme-style';
import { useCatalogue } from '@/stores/use-catalogue-store';
import { useProfileStore } from '@/stores/use-profile-store';
import {
  boxCompletion,
  levelForXp,
  useProgressionStore,
  xpIntoLevel,
} from '@/stores/use-progression-store';

export default function HomeScreen() {
  const router = useRouter();
  const theme = useTheme();
  const firstName = useProfileStore((s) => s.firstName);
  const xp = useProgressionStore((s) => s.xp);
  const streakDays = useProgressionStore((s) => s.streakDays);
  const stepsDone = useProgressionStore((s) => s.stepsDone);
  const unlockedBadgeIds = useProgressionStore((s) => s.unlockedBadgeIds);

  const { data, status, error, load } = useCatalogue();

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

      <Animated.View entering={FadeInDown.duration(400)}>
        <GradientCard>
          <View style={styles.gamificationRow}>
            <View style={styles.gamificationLeft}>
              <ThemedText type="smallBold" style={styles.onPrimaryMuted}>
                Niveau {levelForXp(xp)}
              </ThemedText>
              <ThemedText type="subtitle" style={[styles.onPrimary, styles.rounded]}>
                {xp} XP
              </ThemedText>
              <ProgressBar
                progress={xpIntoLevel(xp) / LEVEL_STEP}
                color="#6D4D2E"
                trackColor="rgba(109,77,46,0.18)"
              />
              <ThemedText type="small" style={styles.onPrimaryMuted}>
                🔥 {streakDays} jours d’affilée
              </ThemedText>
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

      {!data ? (
        status === 'error' ? <CatalogueError message={error} onRetry={load} /> : <CatalogueLoading />
      ) : data.locked ? (
        <CatalogueLocked />
      ) : (
        currentBox &&
        currentTheme && (
          <>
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

            <Animated.View entering={FadeInDown.delay(160).duration(400)}>
              <SectionHeader title="Continuer un tutoriel" actionLabel="Tout voir" onAction={() => router.push('/tutos')} />
              <FlatList
                horizontal
                showsHorizontalScrollIndicator={false}
                data={currentTutorials}
                keyExtractor={(t) => String(t.id)}
                contentContainerStyle={styles.tutorialList}
                renderItem={({ item }) => <TutorialCard tutorial={item} />}
              />
            </Animated.View>
          </>
        )
      )}

      <Animated.View entering={FadeInDown.delay(320).duration(400)}>
        <SectionHeader title="Mes badges" actionLabel="Tout voir" onAction={() => router.push('/profil')} />
        <View style={styles.badgeRow}>
          {badges.slice(0, 3).map((badge) => (
            <BadgeMedal
              key={badge.id}
              emoji={badge.emoji}
              title={badge.title}
              unlocked={unlockedBadgeIds.includes(badge.id)}
            />
          ))}
        </View>
      </Animated.View>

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
    </Screen>
  );
}

const styles = StyleSheet.create({
  gamificationRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.four,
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
