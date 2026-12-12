import { Compass, Flame, Lock, MessageCircle, Sprout, Star, Target, Award, type LucideIcon } from 'lucide-react-native';
import { StyleSheet, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { Radius, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';

const badgeIcons: Record<string, LucideIcon> = {
  'premiere-creation': Sprout,
  'trois-tutos': Target,
  'membre-actif': MessageCircle,
  'serie-7': Flame,
  exploratrice: Compass,
  perfectionniste: Star,
};

export function BadgeIcon({ badgeId, size = 26, color }: { badgeId: string; size?: number; color: string }) {
  const Icon = badgeIcons[badgeId] ?? Award;
  return <Icon size={size} color={color} />;
}

type BadgeMedalProps = {
  badgeId: string;
  title: string;
  description?: string;
  unlocked: boolean;
};

export function BadgeMedal({ badgeId, title, description, unlocked }: BadgeMedalProps) {
  const theme = useTheme();

  return (
    <View style={[styles.container, { backgroundColor: theme.backgroundElement }, !unlocked && styles.locked]}>
      <View style={[styles.medal, { backgroundColor: unlocked ? theme.brandSoft : theme.backgroundSelected }]}>
        {unlocked ? (
          <BadgeIcon badgeId={badgeId} color={theme.brand} />
        ) : (
          <Lock size={24} color={theme.textSecondary} />
        )}
      </View>
      <ThemedText type="smallBold" style={styles.title} numberOfLines={1}>
        {title}
      </ThemedText>
      {description && (
        <ThemedText type="small" themeColor="textSecondary" style={styles.description} numberOfLines={2}>
          {description}
        </ThemedText>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  container: {
    borderRadius: Radius.lg,
    padding: Spacing.three,
    alignItems: 'center',
    gap: Spacing.one,
    flex: 1,
  },
  locked: {
    opacity: 0.45,
  },
  medal: {
    width: 52,
    height: 52,
    borderRadius: Radius.full,
    alignItems: 'center',
    justifyContent: 'center',
  },
  title: {
    textAlign: 'center',
  },
  description: {
    textAlign: 'center',
    fontSize: 12,
    lineHeight: 16,
  },
});
