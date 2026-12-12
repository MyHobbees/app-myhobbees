import { useRouter } from 'expo-router';
import { useState } from 'react';
import { ScrollView, StyleSheet, View } from 'react-native';

import {
  CatalogueEmpty,
  CatalogueError,
  CatalogueLoading,
  CatalogueLocked,
} from '@/components/catalogue-state';
import { ScreenHeader } from '@/components/screen-header';
import { ResponsiveGrid } from '@/components/responsive-grid';
import { Screen } from '@/components/screen';
import { ThemedText } from '@/components/themed-text';
import { TutorialCard } from '@/components/tutorial-card';
import { AppButton } from '@/components/ui/app-button';
import { Chip } from '@/components/ui/chip';
import { SectionHeader } from '@/components/ui/section-header';
import { Spacing } from '@/constants/theme';
import { tutorialsOfBox } from '@/lib/catalogue';
import { themeById } from '@/lib/theme-style';
import { useCatalogue } from '@/stores/use-catalogue-store';
import { isDownloaded, useDownloadsStore } from '@/stores/use-downloads-store';

export default function TutosScreen() {
  const router = useRouter();
  const [filter, setFilter] = useState<string | null>(null);
  const [onlyDownloaded, setOnlyDownloaded] = useState(false);
  const offlineRecords = useDownloadsStore((s) => s.records);
  const downloadsButton = offlineRecords.length > 0 && (
    <AppButton label="Mes téléchargements" variant="secondary" onPress={() => router.push('/telechargements')} />
  );
  const { data, status, error, load } = useCatalogue();

  const header = <ScreenHeader title="Tutoriels" subtitle="Tout le catalogue, débloqué avec votre box" />;

  if (!data) {
    return (
      <Screen>
        {header}
        {status === 'error' ? <CatalogueError message={error} onRetry={load} /> : <CatalogueLoading />}
        {downloadsButton}
      </Screen>
    );
  }

  if (data.locked) {
    return (
      <Screen>
        {header}
        <CatalogueLocked />
      </Screen>
    );
  }

  const availableThemes = data.themes.map((t) => themeById(t.theme));
  const groups = data.boxPlans
    .filter((box) => !filter || themeById(box.theme).id === filter)
    .map((box) => ({
      box,
      tutorials: tutorialsOfBox(data, box.id).filter((t) => !onlyDownloaded || isDownloaded(offlineRecords, t.id)),
    }))
    .filter((group) => group.tutorials.length > 0);

  return (
    <Screen>
      {header}

      {status === 'error' && <CatalogueError message={error} onRetry={load} />}

      {data.tutorials.length === 0 ? (
        <CatalogueEmpty message="Aucun tutoriel n’est encore publié." />
      ) : (
        <>
          <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.chips}>
            <Chip
              label="Tous"
              selected={filter === null && !onlyDownloaded}
              onPress={() => {
                setFilter(null);
                setOnlyDownloaded(false);
              }}
            />
            <Chip
              label="Téléchargés"
              emoji="📥"
              selected={onlyDownloaded}
              onPress={() => setOnlyDownloaded(!onlyDownloaded)}
            />
            {availableThemes.map((theme) => (
              <Chip
                key={theme.id}
                label={theme.name}
                emoji={theme.emoji}
                selected={filter === theme.id}
                onPress={() => setFilter(filter === theme.id ? null : theme.id)}
              />
            ))}
          </ScrollView>

          {downloadsButton}

          {groups.map(({ box, tutorials }) => {
            const boxTheme = themeById(box.theme);
            return (
              <View key={box.id} style={styles.group}>
                <SectionHeader title={`${boxTheme.emoji} ${box.name}`} />
                <ThemedText type="small" themeColor="textSecondary" style={styles.groupMeta}>
                  {boxTheme.name} · Niveau {box.level}
                </ThemedText>
                <ResponsiveGrid>
                  {tutorials.map((tutorial) => (
                    <TutorialCard key={tutorial.id} tutorial={tutorial} wide />
                  ))}
                </ResponsiveGrid>
              </View>
            );
          })}
          {onlyDownloaded && groups.length === 0 && <CatalogueEmpty message="Aucun tutoriel téléchargé." />}
        </>
      )}
    </Screen>
  );
}

const styles = StyleSheet.create({
  chips: {
    gap: Spacing.two,
  },
  group: {
    gap: Spacing.two,
  },
  groupMeta: {
    marginTop: -Spacing.two,
  },
});
