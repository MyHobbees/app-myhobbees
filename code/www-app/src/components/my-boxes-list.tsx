import { useFocusEffect } from 'expo-router';
import { useCallback } from 'react';
import { Alert, Linking, StyleSheet, Text, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { AppButton } from '@/components/ui/app-button';
import { Radius } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { isTrackable, shipmentStatusLabel } from '@/lib/shipments';
import { themeById } from '@/lib/theme-style';
import { useShipments } from '@/stores/use-shipments-store';

export function MyBoxesList() {
  const theme = useTheme();
  const { data, status, error, load } = useShipments();
  useFocusEffect(
    useCallback(() => {
      void load();
    }, [load]),
  );

  if (!data) {
    if (status === 'error') {
      return (
        <View style={styles.list}>
          <ThemedText type="small">{error ?? 'Chargement impossible'}</ThemedText>
          <AppButton label="Réessayer" variant="secondary" onPress={load} style={styles.retry} />
        </View>
      );
    }
    return <ThemedText type="small">Chargement…</ThemedText>;
  }

  if (data.shipments.length === 0) {
    return <ThemedText type="small">Aucune box commandée pour le moment.</ThemedText>;
  }

  return (
    <View style={styles.list}>
      {data.shipments.map((shipment) => {
        const boxTheme = themeById(shipment.box.theme);
        return (
          <View key={shipment.id} style={styles.item}>
            <View style={[styles.emojiWrap, { backgroundColor: theme.surfaceBlue }]}>
              <Text style={styles.emoji}>{boxTheme.emoji}</Text>
            </View>
            <View style={styles.texts}>
              <ThemedText type="smallBold">{shipment.box.name}</ThemedText>
              <ThemedText type="caption">{shipmentStatusLabel(shipment)}</ThemedText>
            </View>
            {isTrackable(shipment) && (
              <AppButton
                label="Suivre"
                variant="secondary"
                onPress={() =>
                  Linking.openURL(shipment.trackingUrl as string).catch(() =>
                    Alert.alert('Suivi indisponible', 'Impossible d’ouvrir le lien de suivi.'),
                  )
                }
              />
            )}
          </View>
        );
      })}
    </View>
  );
}

const styles = StyleSheet.create({
  list: { gap: 10 },
  retry: { alignSelf: 'flex-start' },
  item: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
  },
  emojiWrap: {
    width: 44,
    height: 44,
    borderRadius: Radius.full,
    alignItems: 'center',
    justifyContent: 'center',
  },
  emoji: { fontSize: 22 },
  texts: { flex: 1 },
});
