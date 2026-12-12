import { useRouter } from 'expo-router';
import { Check, Download, Play } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { Badge } from '@/components/ui/badge';
import { Control, Palette, Radius, Tones } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { findBoxPlan, formatDuration, tutorialStatusLabel, type CatalogueTutorial } from '@/lib/catalogue';
import { themeById } from '@/lib/theme-style';
import { useCatalogueStore } from '@/stores/use-catalogue-store';
import { isDownloaded, useDownloadsStore } from '@/stores/use-downloads-store';
import { useProgressionStore } from '@/stores/use-progression-store';

type TutorialCardProps = {
  tutorial: CatalogueTutorial;
  tile?: boolean;
};

const EMPTY_STEPS: string[] = [];

export function TutorialCard({ tutorial, tile }: TutorialCardProps) {
  const router = useRouter();
  const theme = useTheme();
  const tutorialKey = String(tutorial.id);
  const doneSteps = useProgressionStore((s) => (s.stepsDone[tutorialKey] ?? EMPTY_STEPS).length);
  const downloaded = useDownloadsStore((s) => isDownloaded(s.records, tutorialKey));
  const boxPlan = useCatalogueStore((s) => findBoxPlan(s.data, tutorial.boxPlanId));
  const boxTheme = themeById(boxPlan?.theme ?? '');
  const tone = Tones[boxTheme.tone];
  const status = tutorialStatusLabel(tutorial.status, doneSteps, tutorial.stepsCount);
  const completed = status === 'Terminé';
  const meta = [formatDuration(tutorial.durationSec), status].filter(Boolean).join(' · ');
  const open = () => router.push(`/tutorial/${tutorial.id}`);

  if (tile) {
    return (
      <Pressable
        accessibilityRole="link"
        accessibilityLabel={`Lire ${tutorial.title}`}
        onPress={open}
        style={({ pressed }) => [styles.card, { backgroundColor: theme.backgroundElement }, pressed && styles.pressed]}>
        <View style={[styles.cardThumb, { backgroundColor: tone.fill }]}>
          <View style={styles.playLarge}>
            <Play size={Control.iconSize} color={Palette.ink} fill={Palette.ink} />
          </View>
        </View>
        <View style={styles.cardBody}>
          {boxPlan && <Badge label={`#${boxTheme.name}`} tone={boxTheme.tone} />}
          <ThemedText type="h5">{tutorial.title}</ThemedText>
          <ThemedText type="small">{meta}</ThemedText>
          {downloaded && (
            <View style={styles.offline}>
              <Download size={14} color={theme.success} />
              <ThemedText type="captionBold">Disponible hors ligne</ThemedText>
            </View>
          )}
        </View>
      </Pressable>
    );
  }

  return (
    <Pressable
      accessibilityRole="link"
      accessibilityLabel={`Lire ${tutorial.title}`}
      onPress={open}
      style={({ pressed }) => [styles.row, { backgroundColor: theme.backgroundElement }, pressed && styles.pressed]}>
      <View style={[styles.rowThumb, { backgroundColor: tone.fill }]}>
        <View style={styles.playSmall}>
          <Play size={12} color={Palette.ink} fill={Palette.ink} />
        </View>
      </View>
      <View style={styles.rowTexts}>
        {boxPlan && <Badge label={`#${boxTheme.name}`} tone={boxTheme.tone} />}
        <ThemedText type="h5" style={styles.rowTitle} numberOfLines={2}>
          {tutorial.title}
        </ThemedText>
        {meta ? <ThemedText type="caption">{meta}</ThemedText> : null}
      </View>
      {completed ? (
        <View style={[styles.trailing, styles.trailingDone, { backgroundColor: theme.successSoft }]}>
          <Check size={Control.iconSize} color={theme.text} />
        </View>
      ) : downloaded ? (
        <View style={[styles.trailing, { backgroundColor: theme.background }]}>
          <Download size={Control.iconSize} color={theme.text} />
        </View>
      ) : (
        <View style={[styles.trailing, { backgroundColor: theme.background }]}>
          <Play size={Control.iconSize} color={theme.text} />
        </View>
      )}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  pressed: {
    opacity: 0.85,
  },
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    padding: 10,
    borderRadius: Radius.card,
  },
  rowThumb: {
    width: 88,
    height: 66,
    borderRadius: Radius.md,
    alignItems: 'center',
    justifyContent: 'center',
  },
  playSmall: {
    width: 28,
    height: 28,
    borderRadius: Radius.full,
    backgroundColor: Palette.white,
    alignItems: 'center',
    justifyContent: 'center',
  },
  rowTexts: {
    flex: 1,
    minWidth: 0,
    gap: 4,
  },
  rowTitle: {
    fontSize: 16,
    lineHeight: 21,
  },
  trailing: {
    width: Control.height,
    height: Control.height,
    borderRadius: Radius.sm,
    alignItems: 'center',
    justifyContent: 'center',
  },
  trailingDone: {
    borderRadius: Radius.full,
  },
  card: {
    width: '100%',
    borderRadius: Radius.lg,
    overflow: 'hidden',
  },
  cardThumb: {
    aspectRatio: 16 / 9,
    alignItems: 'center',
    justifyContent: 'center',
  },
  playLarge: {
    width: 48,
    height: 48,
    borderRadius: Radius.full,
    backgroundColor: Palette.white,
    alignItems: 'center',
    justifyContent: 'center',
  },
  cardBody: {
    paddingHorizontal: 16,
    paddingTop: 14,
    paddingBottom: 16,
    gap: 8,
  },
  offline: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
  },
});
