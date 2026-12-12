import { useFocusEffect } from 'expo-router';
import { useCallback } from 'react';
import { Alert, Linking, StyleSheet, Text, View } from 'react-native';

import { CText } from '@/components/community/c-text';
import { PillButton } from '@/components/community/pill-button';
import { CommunityColors, CommunityRadius } from '@/constants/community-style';
import { isTrackable, shipmentStatusLabel } from '@/lib/shipments';
import { themeById } from '@/lib/theme-style';
import { useShipments } from '@/stores/use-shipments-store';

export function MyBoxesList() {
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
          <CText variant="small">{error ?? 'Chargement impossible'}</CText>
          <PillButton label="Réessayer" variant="secondary" onPress={load} style={styles.retry} />
        </View>
      );
    }
    return <CText variant="small">Chargement…</CText>;
  }

  if (data.shipments.length === 0) {
    return <CText variant="small">Aucune box commandée pour le moment.</CText>;
  }

  return (
    <View style={styles.list}>
      {data.shipments.map((shipment) => {
        const boxTheme = themeById(shipment.box.theme);
        return (
          <View key={shipment.id} style={styles.item}>
            <View style={styles.emojiWrap}>
              <Text style={styles.emoji}>{boxTheme.emoji}</Text>
            </View>
            <View style={styles.texts}>
              <CText variant="smallStrong">{shipment.box.name}</CText>
              <CText variant="caption">{shipmentStatusLabel(shipment)}</CText>
            </View>
            {isTrackable(shipment) && (
              <PillButton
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
    borderRadius: CommunityRadius.pill,
    backgroundColor: CommunityColors.blue100,
    alignItems: 'center',
    justifyContent: 'center',
  },
  emoji: { fontSize: 22 },
  texts: { flex: 1 },
});
