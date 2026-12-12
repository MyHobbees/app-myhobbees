import { useFocusEffect } from 'expo-router';
import { useCallback } from 'react';
import { Alert, Linking, StyleSheet, Text, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { AppButton } from '@/components/ui/app-button';
import { Radius, Spacing } from '@/constants/theme';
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
          <ThemedText type="small" themeColor="textSecondary">
            {error ?? 'Chargement impossible'}
          </ThemedText>
          <AppButton label="Réessayer" small variant="secondary" onPress={load} />
        </View>
      );
    }
    return (
      <ThemedText type="small" themeColor="textSecondary">
        Chargement…
      </ThemedText>
    );
  }

  if (data.shipments.length === 0) {
    return (
      <ThemedText type="small" themeColor="textSecondary">
        Aucune box commandée pour le moment.
      </ThemedText>
    );
  }

  return (
    <View style={styles.list}>
      {data.shipments.map((shipment) => {
        const boxTheme = themeById(shipment.box.theme);
        return (
          <View key={shipment.id} style={[styles.item, { backgroundColor: theme.backgroundElement }]}>
            <View style={[styles.emojiWrap, { backgroundColor: theme.brandSoft }]}>
              <Text style={styles.emoji}>{boxTheme.emoji}</Text>
            </View>
            <View style={styles.texts}>
              <ThemedText type="smallBold">{shipment.box.name}</ThemedText>
              <ThemedText type="small" themeColor="textSecondary">
                {shipmentStatusLabel(shipment)}
              </ThemedText>
            </View>
            {isTrackable(shipment) && (
              <AppButton
                label="Suivre"
                small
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
  list: { gap: Spacing.two },
  item: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.three,
    borderRadius: Radius.lg,
    padding: Spacing.three,
  },
  emojiWrap: {
    width: 44,
    height: 44,
    borderRadius: Radius.full,
    alignItems: 'center',
    justifyContent: 'center',
  },
  emoji: { fontSize: 22 },
  texts: { flex: 1, gap: 2 },
});
