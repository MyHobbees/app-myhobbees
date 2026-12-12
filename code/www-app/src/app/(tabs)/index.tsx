import { useRouter } from 'expo-router';
import { useEffect } from 'react';
import { StyleSheet, Text, View } from 'react-native';

import { BadgesCard } from '@/components/badges-card';
import { CatalogueError, CatalogueLoading, CatalogueLocked } from '@/components/catalogue-state';
import { NextBoxCard } from '@/components/next-box-card';
import { ProgressionCard } from '@/components/progression-card';
import { PushOptInBanner } from '@/components/push-opt-in';
import { ResponsiveColumns, SideColumn } from '@/components/responsive-columns';
import { ResponsiveGrid } from '@/components/responsive-grid';
import { ResumeCard } from '@/components/resume-card';
import { Screen } from '@/components/screen';
import { ScreenHeader } from '@/components/screen-header';
import { ThemedText } from '@/components/themed-text';
import { TutorialCard } from '@/components/tutorial-card';
import { Card } from '@/components/ui/card';
import { SectionHeader } from '@/components/ui/section-header';
import { Radius, Spacing } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { useTheme } from '@/hooks/use-theme';
import { findBoxPlan, findTutorial, tutorialsOfBox } from '@/lib/catalogue';
import { parisToday, percent } from '@/lib/format';
import { themeById } from '@/lib/theme-style';
import { useCatalogue } from '@/stores/use-catalogue-store';
import { useProfileStore } from '@/stores/use-profile-store';
import { boxCompletion, tutorialProgress, useProgressionStore } from '@/stores/use-progression-store';

const DISCOVER_COUNT = 3;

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
  const journey = currentBox ? [currentBox, ...pastBoxes] : pastBoxes;
  const currentBoxTutorials = currentBox ? tutorialsOfBox(data, currentBox.id) : [];
  const discover = [...currentBoxTutorials, ...(data?.tutorials ?? []).filter((t) => t.boxPlanId !== currentBox?.id)]
    .filter((t) => String(t.id) !== resumeId && tutorialProgress(stepsDone, String(t.id)) < 1)
    .slice(0, DISCOVER_COUNT);

  return (
    <Screen background={desktop ? 'pink' : 'cream'}>
      <ScreenHeader
        title={`Salut ${firstName} !`}
        subtitle={
          desktop && resumeTutorial
            ? 'Prête pour une nouvelle création ? Reprends là où tu t’es arrêtée.'
            : 'Prête pour une nouvelle création ?'
        }
      />

      <ResponsiveColumns sideWidth={320}>
        <SideColumn>
          <ProgressionCard progress={progress} today={parisToday()} />
        </SideColumn>

        {!data ? (
          status === 'error' ? <CatalogueError message={error} onRetry={load} /> : <CatalogueLoading />
        ) : data.locked ? (
          <CatalogueLocked />
        ) : (
          resumeTutorial && (
            <ResumeCard
              tutorial={resumeTutorial}
              box={findBoxPlan(data, resumeTutorial.boxPlanId)}
              doneSteps={(stepsDone[String(resumeTutorial.id)] ?? []).length}
            />
          )
        )}

        <SideColumn>
          <NextBoxCard />
        </SideColumn>

        <PushOptInBanner />

        {data && !data.locked && discover.length > 0 && (
          <View style={styles.section}>
            <SectionHeader
              title="À découvrir ensuite"
              actionLabel="Tout le catalogue"
              onAction={() => router.push('/tutos')}
            />
            {desktop ? (
              <ResponsiveGrid>
                {discover.map((t) => (
                  <TutorialCard key={t.id} tutorial={t} tile />
                ))}
              </ResponsiveGrid>
            ) : (
              <View style={styles.list}>
                {discover.map((t) => (
                  <TutorialCard key={t.id} tutorial={t} />
                ))}
              </View>
            )}
          </View>
        )}

        <SideColumn>
          <BadgesCard badges={latestBadges} />
        </SideColumn>

        {journey.length > 0 && (
          <View style={styles.section}>
            <SectionHeader title="Mon parcours" />
            <View style={styles.list}>
              {journey.map((box) => {
                const boxTheme = themeById(box.theme);
                const done = boxProgress(box.id);
                return (
                  <Card key={box.id} radius={Radius.card} onPress={() => router.push(`/box/${box.id}`)} style={styles.pastBox}>
                    <View style={[styles.pastEmoji, { backgroundColor: theme.surfacePink }]}>
                      <Text style={styles.pastEmojiText}>{boxTheme.emoji}</Text>
                    </View>
                    <View style={styles.pastTexts}>
                      <ThemedText type="h5" style={styles.pastTitle}>
                        {box.name}
                      </ThemedText>
                      <ThemedText type="caption">
                        {boxTheme.name} · Niveau {box.level}
                      </ThemedText>
                    </View>
                    <ThemedText type="smallBold">{done >= 1 ? '✓' : `${percent(done)} %`}</ThemedText>
                  </Card>
                );
              })}
            </View>
          </View>
        )}
      </ResponsiveColumns>
    </Screen>
  );
}

const styles = StyleSheet.create({
  section: {
    gap: Spacing.two,
  },
  list: {
    gap: Spacing.two + 2,
  },
  pastBox: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.three,
  },
  pastEmoji: {
    width: 44,
    height: 44,
    borderRadius: Radius.full,
    alignItems: 'center',
    justifyContent: 'center',
  },
  pastEmojiText: {
    fontSize: 22,
  },
  pastTexts: {
    flex: 1,
    gap: 2,
  },
  pastTitle: {
    fontSize: 16,
    lineHeight: 21,
  },
});
