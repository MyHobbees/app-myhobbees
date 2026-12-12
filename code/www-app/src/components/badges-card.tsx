import { useRouter } from 'expo-router';
import { Pressable, StyleSheet, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { BadgeIcon } from '@/components/ui/badge-medal';
import { Card } from '@/components/ui/card';
import { Palette, Radius } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { useTheme } from '@/hooks/use-theme';
import type { ApiBadge } from '@/lib/progress-api';

const FILLS = [Palette.yellow500, Palette.pink500, Palette.blue500];

export function BadgesCard({ badges }: { badges: ApiBadge[] }) {
  const router = useRouter();
  const theme = useTheme();
  const desktop = useIsDesktop();
  const link = (
    <Pressable accessibilityRole="link" onPress={() => router.push('/profil')} hitSlop={8}>
      <ThemedText type="small" style={{ color: theme.brandDeep }}>
        {desktop ? 'Voir tous mes badges' : 'Tout voir'}
      </ThemedText>
    </Pressable>
  );

  if (desktop) {
    return (
      <Card radius={Radius.xl} padding={20} style={styles.desktopCard}>
        <ThemedText type="h5">Tes badges</ThemedText>
        {badges.length === 0 ? (
          <ThemedText type="small">Termine un tuto pour débloquer ton premier badge.</ThemedText>
        ) : (
          <View style={styles.circles}>
            {badges.map((badge, index) => (
              <View
                key={badge.id}
                accessibilityRole="image"
                accessibilityLabel={`Badge ${badge.title}`}
                style={[styles.circle, styles.circleLarge, { backgroundColor: FILLS[index % FILLS.length] }]}>
                <BadgeIcon badgeId={badge.id} size={22} color={Palette.ink} />
              </View>
            ))}
          </View>
        )}
        <View style={styles.linkRow}>{link}</View>
      </Card>
    );
  }

  return (
    <View style={styles.section}>
      <View style={styles.sectionHeader}>
        <ThemedText type="h5">Tes badges</ThemedText>
        {link}
      </View>
      {badges.length === 0 ? (
        <ThemedText type="small">Termine un tuto pour débloquer ton premier badge.</ThemedText>
      ) : (
        <View style={styles.tiles}>
          {badges.map((badge, index) => (
            <Card key={badge.id} radius={Radius.card} padding={0} style={styles.tile}>
              <View style={[styles.circle, { backgroundColor: FILLS[index % FILLS.length] }]}>
                <BadgeIcon badgeId={badge.id} size={20} color={Palette.ink} />
              </View>
              <ThemedText type="caption" style={styles.tileLabel} numberOfLines={2}>
                {badge.title}
              </ThemedText>
            </Card>
          ))}
        </View>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  section: {
    gap: 10,
  },
  sectionHeader: {
    flexDirection: 'row',
    alignItems: 'baseline',
    justifyContent: 'space-between',
  },
  tiles: {
    flexDirection: 'row',
    gap: 10,
  },
  tile: {
    flex: 1,
    alignItems: 'center',
    gap: 6,
    paddingVertical: 10,
    paddingHorizontal: 6,
  },
  tileLabel: {
    textAlign: 'center',
  },
  circle: {
    width: 40,
    height: 40,
    borderRadius: Radius.full,
    alignItems: 'center',
    justifyContent: 'center',
  },
  circleLarge: {
    width: 48,
    height: 48,
  },
  desktopCard: {
    gap: 12,
  },
  circles: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 10,
  },
  linkRow: {
    alignSelf: 'flex-start',
  },
});
