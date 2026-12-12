import { useRouter } from 'expo-router';
import { useEffect, useState } from 'react';
import { StyleSheet, View } from 'react-native';

import { CatalogueEmpty } from '@/components/catalogue-state';
import { Screen } from '@/components/screen';
import { ScreenHeader } from '@/components/screen-header';
import { ThemedText } from '@/components/themed-text';
import { AppButton } from '@/components/ui/app-button';
import { Radius, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { formatDuration } from '@/lib/catalogue';
import { formatBytes, readStorageUsage } from '@/lib/offline-downloads';
import { useDownloadsStore } from '@/stores/use-downloads-store';

export default function DownloadsScreen() {
  const router = useRouter();
  const theme = useTheme();
  const records = useDownloadsStore((s) => s.records);
  const load = useDownloadsStore((s) => s.load);
  const remove = useDownloadsStore((s) => s.remove);
  const [quota, setQuota] = useState<number | null>(null);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    void readStorageUsage(records).then((usage) => setQuota(usage.quota));
  }, [records]);

  const used = records.reduce((sum, record) => sum + record.size, 0);

  return (
    <Screen withTabInset={false}>
      <ScreenHeader title="Téléchargements" subtitle="Tes tutoriels disponibles sans connexion" />
      <ThemedText type="small" themeColor="textSecondary">
        Espace utilisé : {formatBytes(used)}
        {quota ? ` sur ${formatBytes(quota)} disponibles` : ''}
      </ThemedText>

      {records.length === 0 ? (
        <CatalogueEmpty message="Aucun tutoriel téléchargé." />
      ) : (
        records.map((record) => (
          <View key={record.id} style={[styles.row, { backgroundColor: theme.backgroundElement }]}>
            <View style={styles.texts}>
              <ThemedText type="smallBold" numberOfLines={1}>
                {record.detail.title}
              </ThemedText>
              <ThemedText type="small" themeColor="textSecondary">
                {[formatDuration(record.detail.durationSec), formatBytes(record.size)].filter(Boolean).join(' · ')}
              </ThemedText>
            </View>
            <AppButton label="Voir" variant="secondary" small onPress={() => router.push(`/tutorial/${record.id}`)} />
            <AppButton label="Supprimer" variant="ghost" small onPress={() => void remove(record.id)} />
          </View>
        ))
      )}
      <AppButton label="Retour" variant="ghost" onPress={() => router.back()} />
    </Screen>
  );
}

const styles = StyleSheet.create({
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.two,
    borderRadius: Radius.lg,
    padding: Spacing.three,
  },
  texts: {
    flex: 1,
    gap: 2,
  },
});
