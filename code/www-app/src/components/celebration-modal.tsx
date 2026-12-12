import { PartyPopper } from 'lucide-react-native';
import { Modal, StyleSheet, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { AppButton } from '@/components/ui/app-button';
import { BadgeIcon } from '@/components/ui/badge-medal';
import { Radius, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import type { Celebration } from '@/stores/use-progression-store';

type CelebrationModalProps = {
  celebration: Celebration | null;
  onClose: () => void;
};

export function CelebrationModal({ celebration, onClose }: CelebrationModalProps) {
  const theme = useTheme();
  const title = celebration?.boxCompleted
    ? 'Box terminée !'
    : celebration?.tutorialCompleted
      ? 'Tutoriel terminé !'
      : 'Nouveau badge !';

  return (
    <Modal visible={celebration !== null} transparent animationType="fade" onRequestClose={onClose}>
      <View style={styles.backdrop}>
        <View style={[styles.card, { backgroundColor: theme.background }]}>
          <View style={[styles.icon, { backgroundColor: theme.brandSoft }]}>
            <PartyPopper size={34} color={theme.brand} />
          </View>
          <ThemedText type="subtitle" style={styles.center}>
            {title}
          </ThemedText>
          {celebration && celebration.xpGained > 0 && (
            <ThemedText type="smallBold" style={{ color: theme.brand }}>
              +{celebration.xpGained} XP
            </ThemedText>
          )}
          {celebration?.newBadges.map((badge) => (
            <View key={badge.id} style={[styles.badge, { backgroundColor: theme.backgroundElement }]}>
              <BadgeIcon badgeId={badge.id} color={theme.brand} />
              <View style={styles.badgeTexts}>
                <ThemedText type="smallBold">{badge.title}</ThemedText>
                <ThemedText type="small" themeColor="textSecondary">
                  {badge.description}
                </ThemedText>
              </View>
            </View>
          ))}
          <AppButton label="Continuer" onPress={onClose} />
        </View>
      </View>
    </Modal>
  );
}

const styles = StyleSheet.create({
  backdrop: {
    flex: 1,
    backgroundColor: 'rgba(0,0,0,0.5)',
    alignItems: 'center',
    justifyContent: 'center',
    padding: Spacing.four,
  },
  card: {
    width: '100%',
    maxWidth: 420,
    borderRadius: Radius.lg,
    padding: Spacing.four,
    gap: Spacing.three,
    alignItems: 'center',
  },
  icon: {
    width: 72,
    height: 72,
    borderRadius: Radius.full,
    alignItems: 'center',
    justifyContent: 'center',
  },
  center: {
    textAlign: 'center',
  },
  badge: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.three,
    borderRadius: Radius.lg,
    padding: Spacing.three,
    alignSelf: 'stretch',
  },
  badgeTexts: {
    flex: 1,
    gap: 2,
  },
});
