import { LinearGradient } from 'expo-linear-gradient';
import { useRouter } from 'expo-router';
import { Download, Play } from 'lucide-react-native';
import { Pressable, StyleSheet, Text, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { ProgressBar } from '@/components/ui/progress-bar';
import { Radius, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { findBoxPlan, formatDuration, type CatalogueTutorial } from '@/lib/catalogue';
import { themeById } from '@/lib/theme-style';
import { useCatalogueStore } from '@/stores/use-catalogue-store';
import { isDownloaded, useDownloadsStore } from '@/stores/use-downloads-store';
import { tutorialProgress, useProgressionStore } from '@/stores/use-progression-store';

type TutorialCardProps = {
  tutorial: CatalogueTutorial;
  wide?: boolean;
};

export function TutorialCard({ tutorial, wide }: TutorialCardProps) {
  const router = useRouter();
  const theme = useTheme();
  const stepsDone = useProgressionStore((s) => s.stepsDone);
  const tutorialKey = String(tutorial.id);
  const downloaded = useDownloadsStore((s) => isDownloaded(s.records, tutorialKey));
  const boxPlan = useCatalogueStore((s) => findBoxPlan(s.data, tutorial.boxPlanId));
  const boxTheme = themeById(boxPlan?.theme ?? '');
  const progress = tutorialProgress(stepsDone, tutorialKey);

  return (
    <Pressable
      onPress={() => router.push(`/tutorial/${tutorial.id}`)}
      style={({ pressed }) => [
        styles.card,
        { backgroundColor: theme.backgroundElement },
        wide ? styles.wide : styles.narrow,
        pressed && styles.pressed,
      ]}>
      <LinearGradient colors={boxTheme.gradient} start={{ x: 0, y: 0 }} end={{ x: 1, y: 1 }} style={styles.thumb}>
        <Text style={styles.thumbEmoji}>{boxTheme.emoji}</Text>
        <View style={styles.playBubble}>
          <Play size={13} color="#ffffff" fill="#ffffff" />
        </View>
        {downloaded && (
          <View style={styles.downloadedBubble}>
            <Download size={14} color="#ffffff" />
          </View>
        )}
      </LinearGradient>
      <View style={styles.body}>
        <ThemedText type="smallBold" numberOfLines={1}>
          {tutorial.title}
        </ThemedText>
        <ThemedText type="small" themeColor="textSecondary">
          {[formatDuration(tutorial.durationSec), `+${tutorial.xp} XP`].filter(Boolean).join(' · ')}
        </ThemedText>
        <ProgressBar progress={progress} height={4} />
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  card: {
    borderRadius: Radius.lg,
    overflow: 'hidden',
  },
  narrow: {
    width: 220,
  },
  wide: {
    width: '100%',
  },
  pressed: {
    opacity: 0.85,
  },
  thumb: {
    height: 110,
    alignItems: 'center',
    justifyContent: 'center',
  },
  thumbEmoji: {
    fontSize: 44,
  },
  playBubble: {
    position: 'absolute',
    right: Spacing.two,
    bottom: Spacing.two,
    width: 30,
    height: 30,
    borderRadius: Radius.full,
    backgroundColor: 'rgba(0,0,0,0.35)',
    alignItems: 'center',
    justifyContent: 'center',
  },
  downloadedBubble: {
    position: 'absolute',
    left: Spacing.two,
    top: Spacing.two,
    width: 28,
    height: 28,
    borderRadius: Radius.full,
    backgroundColor: 'rgba(0,0,0,0.35)',
    alignItems: 'center',
    justifyContent: 'center',
  },
  body: {
    padding: Spacing.three,
    gap: Spacing.two,
  },
});
