import { Flame } from 'lucide-react-native';
import { StyleSheet, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { Badge } from '@/components/ui/badge';
import { Card } from '@/components/ui/card';
import { ProgressBar } from '@/components/ui/progress-bar';
import { Control, Palette, Radius } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { percent, weekdayInitial } from '@/lib/format';
import type { Progress } from '@/lib/progress-api';

type ProgressionCardProps = {
  progress: Progress | null;
  today: string;
};

export function ProgressionCard({ progress, today }: ProgressionCardProps) {
  const theme = useTheme();
  const streak = progress?.streak ?? 0;
  const levelSpan = (progress?.xpIntoLevel ?? 0) + (progress?.xpToNextLevel ?? 0);
  const ratio = levelSpan > 0 ? (progress?.xpIntoLevel ?? 0) / levelSpan : 0;

  return (
    <Card tone="yellow" padding={16} style={styles.card}>
      <View style={styles.top}>
        <View style={styles.identity}>
          <View style={styles.icon}>
            <Flame size={22} color={Palette.ink} />
          </View>
          <View style={styles.texts}>
            <ThemedText type="h5">{streak > 1 ? `Série de ${streak} jours` : `Série de ${streak} jour`}</ThemedText>
            <ThemedText type="small">Niveau {progress?.level ?? 1}</ThemedText>
          </View>
        </View>
        <Badge label={`${progress?.xpIntoLevel ?? 0} / ${levelSpan} pts`} tone="blue" />
      </View>
      <View
        accessibilityRole="progressbar"
        accessibilityLabel="Points vers le niveau suivant"
        accessibilityValue={{ min: 0, max: 100, now: percent(ratio) }}>
        <ProgressBar progress={ratio} height={10} trackColor={Palette.white} />
      </View>
      <View style={styles.week}>
        {(progress?.weeklyActivity ?? []).map((day) => (
          <View
            key={day.date}
            style={[
              styles.day,
              { backgroundColor: day.active ? theme.primary : Palette.white },
              !day.active && day.date === today && styles.today,
            ]}>
            <ThemedText type="caption" style={{ color: Palette.ink }}>
              {weekdayInitial(day.date)}
            </ThemedText>
          </View>
        ))}
      </View>
    </Card>
  );
}

const styles = StyleSheet.create({
  card: {
    gap: 12,
  },
  top: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 8,
  },
  identity: {
    flex: 1,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
  },
  icon: {
    width: Control.height,
    height: Control.height,
    borderRadius: Radius.full,
    backgroundColor: Palette.white,
    alignItems: 'center',
    justifyContent: 'center',
  },
  texts: {
    flex: 1,
  },
  week: {
    flexDirection: 'row',
    gap: 6,
  },
  day: {
    flex: 1,
    alignItems: 'center',
    paddingVertical: 4,
    borderRadius: Radius.full,
    borderWidth: 1,
    borderColor: 'transparent',
  },
  today: {
    borderStyle: 'dashed',
    borderColor: Palette.brown500,
  },
});
