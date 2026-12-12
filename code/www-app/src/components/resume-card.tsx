import { useRouter } from 'expo-router';
import { Play } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { AppButton } from '@/components/ui/app-button';
import { Badge } from '@/components/ui/badge';
import { Card } from '@/components/ui/card';
import { ProgressBar } from '@/components/ui/progress-bar';
import { Palette, Radius, Tones } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { useTheme } from '@/hooks/use-theme';
import type { CatalogueBoxPlan, CatalogueTutorial } from '@/lib/catalogue';
import { formatDuration } from '@/lib/catalogue';
import { themeById } from '@/lib/theme-style';

type ResumeCardProps = {
  tutorial: CatalogueTutorial;
  box?: CatalogueBoxPlan;
  doneSteps: number;
};

export function ResumeCard({ tutorial, box, doneSteps }: ResumeCardProps) {
  const router = useRouter();
  const theme = useTheme();
  const desktop = useIsDesktop();
  const boxTheme = themeById(box?.theme ?? '');
  const total = tutorial.stepsCount;
  const remaining = total - doneSteps;
  const step = Math.min(doneSteps + 1, Math.max(total, 1));
  const duration = formatDuration(tutorial.durationSec);
  const stepLabel = total > 0 ? `Étape ${step} sur ${total}` : null;
  const ratio = total > 0 ? doneSteps / total : 0;
  const open = () => router.push(`/tutorial/${tutorial.id}`);

  const thumb = (
    <Pressable
      accessibilityRole="link"
      accessibilityLabel={`Reprendre ${tutorial.title}`}
      onPress={open}
      style={[styles.thumb, desktop ? styles.thumbDesktop : styles.thumbMobile, { backgroundColor: Tones[boxTheme.tone].fill }]}>
      <View style={[styles.play, desktop && styles.playDesktop]}>
        <Play size={desktop ? 24 : 14} color={Palette.ink} fill={Palette.ink} />
      </View>
    </Pressable>
  );

  if (desktop) {
    return (
      <Card radius={Radius.xl} padding={20} style={styles.desktopCard}>
        {thumb}
        <View style={styles.desktopTexts}>
          <Badge label={[`#${boxTheme.name}`, stepLabel].filter(Boolean).join(' · ')} tone="redOnWhite" />
          <ThemedText type="subtitle">{tutorial.title}</ThemedText>
          {tutorial.description ? <ThemedText type="default">{tutorial.description}</ThemedText> : null}
          <ProgressBar progress={ratio} height={8} trackColor={theme.surfacePink} />
          <View style={styles.actions}>
            <AppButton label="Reprendre le tuto" icon={Play} fillIcon onPress={open} />
            {box && <AppButton label="Voir la box" variant="outline" onPress={() => router.push(`/box/${box.id}`)} />}
          </View>
        </View>
      </Card>
    );
  }

  return (
    <Card padding={12} style={styles.mobileCard}>
      <View style={styles.mobileTop}>
        {thumb}
        <View style={styles.mobileTexts}>
          {total > 0 && remaining === 1 ? <ThemedText type="captionBold">Plus qu’une étape !</ThemedText> : null}
          <ThemedText type="h5">{tutorial.title}</ThemedText>
          <ThemedText type="small">{[stepLabel, duration].filter(Boolean).join(' · ')}</ThemedText>
        </View>
      </View>
      <ProgressBar progress={ratio} height={6} trackColor={theme.surfacePink} />
      <AppButton label="Reprendre le tuto" icon={Play} fillIcon onPress={open} />
    </Card>
  );
}

const styles = StyleSheet.create({
  thumb: {
    alignItems: 'center',
    justifyContent: 'center',
  },
  thumbMobile: {
    width: 96,
    height: 72,
    borderRadius: Radius.md,
  },
  thumbDesktop: {
    flexBasis: 280,
    flexGrow: 1,
    aspectRatio: 16 / 9,
    borderRadius: Radius.card,
  },
  play: {
    width: 32,
    height: 32,
    borderRadius: Radius.full,
    backgroundColor: Palette.white,
    alignItems: 'center',
    justifyContent: 'center',
  },
  playDesktop: {
    width: 64,
    height: 64,
  },
  mobileCard: {
    gap: 12,
  },
  mobileTop: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
  },
  mobileTexts: {
    flex: 1,
    minWidth: 0,
    gap: 4,
  },
  desktopCard: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    alignItems: 'center',
    gap: 24,
  },
  desktopTexts: {
    flexBasis: 260,
    flexGrow: 1,
    gap: 10,
  },
  actions: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 8,
    marginTop: 4,
  },
});
