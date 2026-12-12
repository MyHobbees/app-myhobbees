import { useState } from 'react';
import { ScrollView, StyleSheet, View } from 'react-native';

import {
  CatalogueEmpty,
  CatalogueError,
  CatalogueLoading,
  CatalogueLocked,
} from '@/components/catalogue-state';
import { ScreenHeader } from '@/components/screen-header';
import { Screen } from '@/components/screen';
import { ThemedText } from '@/components/themed-text';
import { TutorialCard } from '@/components/tutorial-card';
import { Chip } from '@/components/ui/chip';
import { SectionHeader } from '@/components/ui/section-header';
import { Spacing } from '@/constants/theme';
import { tutorialsOfBox } from '@/lib/catalogue';
import { themeById } from '@/lib/theme-style';
import { useCatalogue } from '@/stores/use-catalogue-store';
import { useProgressionStore } from '@/stores/use-progression-store';

export default function TutosScreen() {
  const [filter, setFilter] = useState<string | null>(null);
  const downloads = useProgressionStore((s) => s.downloads);
  const { data, status, error, load } = useCatalogue();

  const header = <ScreenHeader title="Tutoriels" subtitle="Tout le catalogue, débloqué avec votre box" />;

  if (!data) {
    return (
      <Screen>
        {header}
        {status === 'error' ? <CatalogueError message={error} onRetry={load} /> : <CatalogueLoading />}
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
  const downloaded = data.tutorials.filter((t) => downloads[String(t.id)]?.status === 'done');
  const groups = data.boxPlans
    .filter((box) => !filter || themeById(box.theme).id === filter)
    .map((box) => ({ box, tutorials: tutorialsOfBox(data, box.id) }))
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
            <Chip label="Tous" selected={filter === null} onPress={() => setFilter(null)} />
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

          {downloaded.length > 0 && !filter && (
            <View style={styles.group}>
              <SectionHeader title="Hors ligne 📥" />
              <View style={styles.list}>
                {downloaded.map((tutorial) => (
                  <TutorialCard key={tutorial.id} tutorial={tutorial} wide />
                ))}
              </View>
            </View>
          )}

          {groups.map(({ box, tutorials }) => {
            const boxTheme = themeById(box.theme);
            return (
              <View key={box.id} style={styles.group}>
                <SectionHeader title={`${boxTheme.emoji} ${box.name}`} />
                <ThemedText type="small" themeColor="textSecondary" style={styles.groupMeta}>
                  {boxTheme.name} · Niveau {box.level}
                </ThemedText>
                <View style={styles.list}>
                  {tutorials.map((tutorial) => (
                    <TutorialCard key={tutorial.id} tutorial={tutorial} wide />
                  ))}
                </View>
              </View>
            );
          })}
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
  list: {
    gap: Spacing.three,
  },
});
