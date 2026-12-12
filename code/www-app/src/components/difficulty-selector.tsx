import { useState } from 'react';
import { Alert, Pressable, StyleSheet, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { Radius, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import {
  DifficultyDescriptions,
  DifficultyLabels,
  type Difficulty,
} from '@/lib/mock/gamification';
import { useProfileStore } from '@/stores/use-profile-store';

const options: Difficulty[] = ['decouverte', 'niveau1', 'approfondissement'];
const CHANGE_DEADLINE_MS = 7 * 24 * 60 * 60 * 1000;

function formatDate(date: Date) {
  return date.toLocaleDateString('fr-FR', { day: 'numeric', month: 'long' });
}

export function DifficultySelector() {
  const theme = useTheme();
  const difficulty = useProfileStore((s) => s.difficulty);
  const setDifficulty = useProfileStore((s) => s.setDifficulty);
  const subscriptionTheme = useProfileStore((s) => s.subscriptionTheme);
  const nextShipmentDate = useProfileStore((s) => s.nextShipmentDate);

  const [now] = useState(() => Date.now());

  if (!subscriptionTheme) return null;

  const shipment = new Date(nextShipmentDate);
  const deadline = new Date(shipment.getTime() - CHANGE_DEADLINE_MS);
  const locked = now >= deadline.getTime();
  const reopenDate = new Date(shipment.getTime() + 24 * 60 * 60 * 1000);

  const choose = (option: Difficulty) => {
    if (locked || option === difficulty) return;
    Alert.alert(
      'Changer la difficulté ?',
      `Votre prochaine box sera en « ${DifficultyLabels[option]} ». Vous pouvez modifier ce choix jusqu’au ${formatDate(deadline)}.`,
      [
        { text: 'Annuler', style: 'cancel' },
        { text: 'Confirmer', onPress: () => setDifficulty(option) },
      ],
    );
  };

  return (
    <View style={styles.container}>
      {options.map((option) => {
        const selected = option === difficulty;
        return (
          <Pressable
            key={option}
            disabled={locked}
            onPress={() => choose(option)}
            style={[
              styles.option,
              { backgroundColor: theme.backgroundElement },
              locked && { opacity: 0.5 },
              selected && { borderColor: theme.brand, borderWidth: 1.5, backgroundColor: theme.brandSoft },
            ]}>
            <View style={[styles.radio, { borderColor: selected ? theme.brand : theme.textSecondary }]}>
              {selected && <View style={[styles.radioDot, { backgroundColor: theme.brand }]} />}
            </View>
            <View style={styles.texts}>
              <ThemedText type="smallBold" style={selected ? { color: theme.brand } : undefined}>
                {DifficultyLabels[option]}
              </ThemedText>
              <ThemedText type="small" themeColor="textSecondary" style={styles.description}>
                {DifficultyDescriptions[option]}
              </ThemedText>
            </View>
          </Pressable>
        );
      })}
      <ThemedText type="small" themeColor="textSecondary" style={styles.note}>
        {locked
          ? `Choix verrouillé, votre box part le ${formatDate(shipment)}. Il rouvrira après cet envoi, vers le ${formatDate(reopenDate)}.`
          : `S’applique à votre prochaine box uniquement. Modifiable jusqu’au ${formatDate(deadline)}.`}
      </ThemedText>
    </View>
  );
}

const styles = StyleSheet.create({
  container: {
    gap: Spacing.two,
  },
  option: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.three,
    borderRadius: Radius.lg,
    padding: Spacing.three,
  },
  radio: {
    width: 20,
    height: 20,
    borderRadius: Radius.full,
    borderWidth: 2,
    alignItems: 'center',
    justifyContent: 'center',
  },
  radioDot: {
    width: 10,
    height: 10,
    borderRadius: Radius.full,
  },
  texts: {
    flex: 1,
    gap: 1,
  },
  description: {
    fontSize: 12,
    lineHeight: 16,
  },
  note: {
    fontSize: 12,
    marginTop: Spacing.one,
  },
});
