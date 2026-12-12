import { useFocusEffect, useRouter } from 'expo-router';
import { useCallback } from 'react';
import { StyleSheet, Text, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { GradientCard } from '@/components/ui/gradient-card';
import { Spacing } from '@/constants/theme';
import { formatShipmentDate } from '@/lib/shipments';
import { themeById } from '@/lib/theme-style';
import { useShipments } from '@/stores/use-shipments-store';

export function NextBoxCard() {
  const router = useRouter();
  const { data, load } = useShipments();
  useFocusEffect(
    useCallback(() => {
      void load();
    }, [load]),
  );
  const next = data?.nextShipment;
  if (!next) return null;

  const style = next.box ? themeById(next.box.theme) : null;

  return (
    <GradientCard colors={style?.gradient} onPress={() => router.push('/profil')}>
      <View style={styles.row}>
        <Text style={styles.emoji}>{style?.emoji ?? '🎁'}</Text>
        <View style={styles.texts}>
          <ThemedText type="small" style={styles.muted}>
            Prochaine box · {formatShipmentDate(next.date)}
          </ThemedText>
          <ThemedText type="smallBold" style={styles.title}>
            {next.box ? next.box.name : 'Ta prochaine box'}
          </ThemedText>
          <ThemedText type="small" style={styles.muted}>
            {next.canChange
              ? `Choisir la difficulté jusqu’au ${formatShipmentDate(next.changeDeadline)} →`
              : 'Voir mes expéditions →'}
          </ThemedText>
        </View>
      </View>
    </GradientCard>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: 'row', alignItems: 'center', gap: Spacing.three },
  emoji: { fontSize: 44 },
  texts: { flex: 1, gap: 2 },
  title: { color: '#ffffff', fontSize: 19, lineHeight: 24 },
  muted: { color: 'rgba(255,255,255,0.85)' },
});
