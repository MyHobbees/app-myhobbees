import { useRouter } from 'expo-router';
import { Check, Download, Info } from 'lucide-react-native';
import { useState } from 'react';
import { ScrollView, StyleSheet, View } from 'react-native';

import {
  CatalogueEmpty,
  CatalogueError,
  CatalogueLoading,
  CatalogueLocked,
} from '@/components/catalogue-state';
import { NotificationsBell } from '@/components/notifications-bell';
import { ResponsiveGrid } from '@/components/responsive-grid';
import { Screen } from '@/components/screen';
import { ThemedText } from '@/components/themed-text';
import { TutorialCard } from '@/components/tutorial-card';
import { Card } from '@/components/ui/card';
import { Chip } from '@/components/ui/chip';
import { IconButton } from '@/components/ui/icon-button';
import { SearchField } from '@/components/ui/search-field';
import { Spacing } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { useTheme } from '@/hooks/use-theme';
import { matchesSearch } from '@/lib/catalogue';
import { formatBytes } from '@/lib/offline-downloads';
import { themeById } from '@/lib/theme-style';
import { useCatalogue } from '@/stores/use-catalogue-store';
import { isDownloaded, useDownloadsStore } from '@/stores/use-downloads-store';

export default function TutosScreen() {
  const router = useRouter();
  const desktop = useIsDesktop();
  const theme = useTheme();
  const [filter, setFilter] = useState<string | null>(null);
  const [onlyDownloaded, setOnlyDownloaded] = useState(false);
  const [query, setQuery] = useState('');
  const offlineRecords = useDownloadsStore((s) => s.records);
  const { data, status, error, load } = useCatalogue();

  const unlocked = Boolean(data && !data.locked && data.tutorials.length > 0);
  const search = unlocked && (
    <SearchField
      label="Rechercher un tuto"
      placeholder="Rechercher un tuto, une technique…"
      value={query}
      onChangeText={setQuery}
      style={desktop ? styles.searchDesktop : undefined}
    />
  );
  const availableThemes = (data?.themes ?? []).map((t) => themeById(t.theme));
  const chips = unlocked && (
    <>
      <Chip
        label="Tous"
        selected={filter === null && !onlyDownloaded}
        onPress={() => {
          setFilter(null);
          setOnlyDownloaded(false);
        }}
      />
      {availableThemes.map((theme) => (
        <Chip
          key={theme.id}
          label={theme.name}
          selected={filter === theme.id}
          onPress={() => setFilter(filter === theme.id ? null : theme.id)}
        />
      ))}
      <Chip label="Téléchargés" selected={onlyDownloaded} onPress={() => setOnlyDownloaded(!onlyDownloaded)} />
    </>
  );

  const header = desktop ? (
    <View style={styles.desktopHeader}>
      <View style={styles.desktopTitles}>
        <ThemedText type="title" accessibilityRole="header">
          Les tutos
        </ThemedText>
        <ThemedText type="default">
          {unlocked
            ? 'Tout le catalogue est débloqué pour toi ! Des vidéos courtes et concrètes, à ton rythme.'
            : 'Des vidéos courtes et concrètes, à ton rythme.'}
        </ThemedText>
      </View>
      <View style={styles.desktopTools}>
        {search}
        <IconButton
          icon={Download}
          label="Mes téléchargements"
          tone="blue"
          onPress={() => router.push('/telechargements')}
        />
      </View>
    </View>
  ) : (
    <>
      <View style={styles.mobileTitleRow}>
        <ThemedText type="h4" accessibilityRole="header">
          Les tutos
        </ThemedText>
        <View style={styles.mobileActions}>
          <IconButton
            icon={Download}
            label="Mes téléchargements"
            tone="blue"
            onPress={() => router.push('/telechargements')}
          />
          <NotificationsBell />
        </View>
      </View>
      {search}
      {unlocked && (
        <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.chipsRow}>
          {chips}
        </ScrollView>
      )}
    </>
  );

  const tutorials = (data?.tutorials ?? [])
    .filter((t) => !filter || themeById(data?.boxPlans.find((b) => b.id === t.boxPlanId)?.theme ?? '').id === filter)
    .filter((t) => !onlyDownloaded || isDownloaded(offlineRecords, t.id))
    .filter((t) => matchesSearch(t, query));
  const offlineSize = offlineRecords.reduce((sum, record) => sum + record.size, 0);

  return (
    <Screen background={desktop ? 'blue' : 'pink'} header={header}>
      {desktop && unlocked && <View style={styles.chipsWrap}>{chips}</View>}

      {!data ? (
        status === 'error' ? <CatalogueError message={error} onRetry={load} /> : <CatalogueLoading />
      ) : data.locked ? (
        <CatalogueLocked />
      ) : data.tutorials.length === 0 ? (
        <CatalogueEmpty message="Aucun tutoriel n’est encore publié." />
      ) : (
        <>
          {status === 'error' && <CatalogueError message={error} onRetry={load} />}

          <Card tone="yellow" radius={16} padding={0} style={styles.banner}>
            {desktop ? <Info size={20} color={theme.text} /> : <Check size={20} color={theme.text} />}
            <ThemedText type="small" style={styles.bannerText}>
              {desktop && offlineRecords.length > 0
                ? `Télécharge un tuto pour le regarder sans connexion. ${offlineRecords.length} tuto${offlineRecords.length > 1 ? 's' : ''} · ${formatBytes(offlineSize)} déjà téléchargés.`
                : desktop
                  ? 'Télécharge un tuto pour le regarder sans connexion : il reste disponible dans ce navigateur, même hors ligne.'
                  : 'Tout le catalogue est débloqué pour toi !'}
            </ThemedText>
          </Card>

          {tutorials.length === 0 ? (
            <CatalogueEmpty
              message={onlyDownloaded && !query ? 'Aucun tutoriel téléchargé.' : 'Aucun tuto ne correspond à ta recherche.'}
            />
          ) : (
            <ResponsiveGrid columns={4} gap={desktop ? 20 : Spacing.two + 2}>
              {tutorials.map((tutorial) => (
                <TutorialCard key={tutorial.id} tutorial={tutorial} tile={desktop} />
              ))}
            </ResponsiveGrid>
          )}
        </>
      )}
    </Screen>
  );
}

const styles = StyleSheet.create({
  mobileTitleRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
  },
  mobileActions: {
    flexDirection: 'row',
    gap: Spacing.two,
  },
  chipsRow: {
    gap: Spacing.two,
  },
  chipsWrap: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: Spacing.two,
  },
  desktopHeader: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    alignItems: 'flex-end',
    justifyContent: 'space-between',
    gap: Spacing.three,
  },
  desktopTitles: {
    flexShrink: 1,
    gap: 6,
  },
  desktopTools: {
    flexShrink: 1,
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.two,
  },
  searchDesktop: {
    width: 380,
    maxWidth: '100%',
  },
  banner: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    paddingVertical: 10,
    paddingHorizontal: 14,
  },
  bannerText: {
    flex: 1,
  },
});
