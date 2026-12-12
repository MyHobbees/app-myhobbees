import { useRouter } from 'expo-router';
import { ArrowLeft, Play, Trash2, WifiOff } from 'lucide-react-native';
import { useEffect, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';

import { CatalogueEmpty } from '@/components/catalogue-state';
import { Screen } from '@/components/screen';
import { ThemedText } from '@/components/themed-text';
import { Badge } from '@/components/ui/badge';
import { Card } from '@/components/ui/card';
import { IconButton } from '@/components/ui/icon-button';
import { ProgressBar } from '@/components/ui/progress-bar';
import { Palette, Radius, Spacing, Tones } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { useOnline } from '@/hooks/use-online';
import { useTheme } from '@/hooks/use-theme';
import { findBoxPlan, findTutorial, formatDuration } from '@/lib/catalogue';
import { formatBytes, readStorageUsage } from '@/lib/offline-downloads';
import { percent } from '@/lib/format';
import { themeById } from '@/lib/theme-style';
import { useCatalogueStore } from '@/stores/use-catalogue-store';
import { useDownloadsStore } from '@/stores/use-downloads-store';

export default function DownloadsScreen() {
  const router = useRouter();
  const theme = useTheme();
  const desktop = useIsDesktop();
  const online = useOnline();
  const catalogue = useCatalogueStore((s) => s.data);
  const records = useDownloadsStore((s) => s.records);
  const active = useDownloadsStore((s) => s.active);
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
  const pending = Object.entries(active);
  const back = (
    <IconButton icon={ArrowLeft} label="Retour" tone="white" onPress={() => router.back()} />
  );

  const header = (
    <View style={styles.headerRow}>
      {back}
      <ThemedText type={desktop ? 'title' : 'h4'} accessibilityRole="header">
        Mes téléchargements
      </ThemedText>
    </View>
  );

  return (
    <Screen withTabInset={false} background="blue" header={header} topNav>
      {!online && (
        <Card tone="yellow" radius={Radius.card} padding={0} style={styles.offlineBanner}>
          <WifiOff size={20} color={theme.text} />
          <View style={styles.offlineTexts}>
            <ThemedText type="smallBold">Tu es hors ligne</ThemedText>
            <ThemedText type="small">Pas de panique : tes tutos téléchargés restent disponibles !</ThemedText>
          </View>
        </Card>
      )}

      {records.length > 0 && (
        <View style={styles.usage}>
          <View style={styles.usageRow}>
            <ThemedText type="smallBold">
              {records.length} tuto{records.length > 1 ? 's' : ''} · {formatBytes(used)}
            </ThemedText>
            <ThemedText type="small">{quota ? `sur ${formatBytes(quota)} disponibles` : 'dans ce navigateur'}</ThemedText>
          </View>
          {quota ? (
            <ProgressBar progress={used / quota} height={6} color={Palette.blue700} trackColor={Palette.white} />
          ) : null}
        </View>
      )}

      {records.length === 0 && pending.length === 0 ? (
        <CatalogueEmpty message="Aucun tutoriel téléchargé." />
      ) : (
        <View style={styles.list}>
          {records.map((record) => {
            const box = findBoxPlan(catalogue, record.detail.boxPlanId);
            const boxTheme = box ? themeById(box.theme) : null;
            const meta = [boxTheme?.name, formatDuration(record.detail.durationSec), formatBytes(record.size)]
              .filter(Boolean)
              .join(' · ');
            return (
              <Card key={record.id} radius={Radius.card} padding={10} style={styles.row}>
                <Pressable
                  accessibilityRole="link"
                  accessibilityLabel={`Lire ${record.detail.title}`}
                  onPress={() => router.push(`/tutorial/${record.id}`)}
                  style={[styles.thumb, { backgroundColor: Tones[boxTheme?.tone ?? 'yellow'].fill }]}>
                  <View style={styles.play}>
                    <Play size={12} color={Palette.ink} fill={Palette.ink} />
                  </View>
                </Pressable>
                <View style={styles.texts}>
                  <ThemedText type="h5" style={styles.title} numberOfLines={2}>
                    {record.detail.title}
                  </ThemedText>
                  <ThemedText type="caption">{meta}</ThemedText>
                </View>
                <IconButton
                  icon={Trash2}
                  label={`Supprimer ${record.detail.title}`}
                  tone="pink"
                  onPress={() => void remove(record.id)}
                />
              </Card>
            );
          })}
          {pending.map(([id, ratio]) => (
            <Card key={id} radius={Radius.card} padding={0} style={styles.pending}>
              <View style={styles.pendingTop}>
                <ThemedText type="h5" style={styles.title} numberOfLines={2}>
                  {findTutorial(catalogue, id)?.title ?? 'Téléchargement'}
                </ThemedText>
                <Badge label={`En cours · ${percent(ratio)} %`} tone="blue" />
              </View>
              <ProgressBar progress={ratio} height={6} color={Palette.blue700} trackColor={theme.surfaceBlue} />
            </Card>
          ))}
        </View>
      )}
    </Screen>
  );
}

const styles = StyleSheet.create({
  headerRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.two,
  },
  offlineBanner: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: 12,
    paddingVertical: 12,
    paddingHorizontal: 14,
  },
  offlineTexts: {
    flex: 1,
  },
  usage: {
    gap: 6,
  },
  usageRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    gap: Spacing.two,
  },
  list: {
    gap: 12,
  },
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
  },
  thumb: {
    width: 72,
    height: 56,
    borderRadius: Radius.md,
    alignItems: 'center',
    justifyContent: 'center',
  },
  play: {
    width: 28,
    height: 28,
    borderRadius: Radius.full,
    backgroundColor: Palette.white,
    alignItems: 'center',
    justifyContent: 'center',
  },
  texts: {
    flex: 1,
    minWidth: 0,
    gap: 2,
  },
  title: {
    fontSize: 16,
    lineHeight: 21,
  },
  pending: {
    gap: 8,
    paddingVertical: 12,
    paddingHorizontal: 14,
  },
  pendingTop: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: Spacing.two,
  },
});
