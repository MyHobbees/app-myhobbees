import { LinearGradient } from 'expo-linear-gradient';
import { useLocalSearchParams, useRouter } from 'expo-router';
import { ArrowLeft } from 'lucide-react-native';
import { useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';

import { RatingModal } from '@/components/rating-modal';
import { CatalogueError, CatalogueLoading, CatalogueLocked } from '@/components/catalogue-state';
import { Screen } from '@/components/screen';
import { ThemedText } from '@/components/themed-text';
import { TutorialCard } from '@/components/tutorial-card';
import { AppButton } from '@/components/ui/app-button';
import { ProgressBar } from '@/components/ui/progress-bar';
import { SectionHeader } from '@/components/ui/section-header';
import { StarRating } from '@/components/ui/star-rating';
import { Radius, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { findBoxPlan, tutorialsOfBox } from '@/lib/catalogue';
import { themeById } from '@/lib/theme-style';
import { useCatalogue } from '@/stores/use-catalogue-store';
import { boxCompletion, boxRating, useProgressionStore } from '@/stores/use-progression-store';

export default function BoxScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const router = useRouter();
  const theme = useTheme();
  const { data, status, error, load } = useCatalogue();
  const box = findBoxPlan(data, id);

  const stepsDone = useProgressionStore((s) => s.stepsDone);
  const localRating = useProgressionStore((s) => (box ? s.ratings[String(box.id)] : undefined));
  const rateBox = useProgressionStore((s) => s.rateBox);
  const [ratingVisible, setRatingVisible] = useState(false);
  const rating = boxRating(localRating, box);

  if (!data) {
    return (
      <Screen withTabInset={false} topNav>
        {status === 'error' ? (
          <CatalogueError message={error} onRetry={load} />
        ) : (
          <CatalogueLoading />
        )}
      </Screen>
    );
  }

  if (data.locked) {
    return (
      <Screen withTabInset={false} topNav>
        <CatalogueLocked />
      </Screen>
    );
  }

  if (!box) {
    return (
      <Screen withTabInset={false} topNav>
        <ThemedText type="small" themeColor="textSecondary">
          Box introuvable.
        </ThemedText>
        <AppButton label="Retour" onPress={() => router.back()} />
      </Screen>
    );
  }

  const boxTheme = themeById(box.theme);
  const completion = boxCompletion(stepsDone, box.id);
  const boxTutorials = tutorialsOfBox(data, box.id);

  return (
    <Screen withTabInset={false} topNav>
      <LinearGradient
        colors={boxTheme.gradient}
        start={{ x: 0, y: 0 }}
        end={{ x: 1, y: 1 }}
        style={styles.hero}
      >
        <Pressable
          onPress={() => router.back()}
          style={({ pressed }) => [styles.back, pressed && styles.pressed]}
        >
          <ArrowLeft size={19} color="#ffffff" />
        </Pressable>
        <Text style={styles.heroEmoji}>{boxTheme.emoji}</Text>
        <ThemedText type="small" style={styles.onGradientMuted}>
          {boxTheme.name} · Niveau {box.level}
        </ThemedText>
        <ThemedText type="subtitle" style={styles.heroTitle}>
          {box.name}
        </ThemedText>
        <View style={styles.heroProgress}>
          <ProgressBar progress={completion} color="#ffffff" trackColor="rgba(255,255,255,0.25)" />
          <ThemedText type="small" style={styles.onGradientMuted}>
            {Math.round(completion * 100)}% terminé
          </ThemedText>
        </View>
      </LinearGradient>

      {rating && (
        <Pressable
          onPress={() => setRatingVisible(true)}
          accessibilityRole="button"
          accessibilityLabel="Modifier votre avis"
          style={[styles.ratingCard, { backgroundColor: theme.backgroundElement }]}
        >
          <ThemedText type="smallBold">Votre avis</ThemedText>
          <StarRating value={rating.stars} size={20} />
          {rating.comment ? (
            <ThemedText type="small" themeColor="textSecondary">
              « {rating.comment} »
            </ThemedText>
          ) : null}
          <ThemedText type="small" themeColor="textSecondary">
            Modifier
          </ThemedText>
        </Pressable>
      )}

      <RatingModal
        visible={ratingVisible}
        boxTitle={box.name}
        title="Votre avis"
        initialStars={rating?.stars}
        initialComment={rating?.comment}
        onSubmit={(stars, comment) => rateBox(String(box.id), stars, comment)}
        onClose={() => setRatingVisible(false)}
      />

      <View>
        <SectionHeader title="Les tutoriels de cette box" />
        <View style={styles.list}>
          {boxTutorials.map((tutorial) => (
            <TutorialCard key={tutorial.id} tutorial={tutorial} />
          ))}
        </View>
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  hero: {
    borderRadius: Radius.xl,
    padding: Spacing.four,
    alignItems: 'center',
    gap: Spacing.one,
  },
  back: {
    position: 'absolute',
    top: Spacing.three,
    left: Spacing.three,
    width: 36,
    height: 36,
    borderRadius: Radius.full,
    backgroundColor: 'rgba(0,0,0,0.3)',
    alignItems: 'center',
    justifyContent: 'center',
  },
  pressed: {
    opacity: 0.75,
  },
  heroEmoji: {
    fontSize: 64,
    marginTop: Spacing.three,
  },
  onGradientMuted: {
    color: 'rgba(255,255,255,0.85)',
  },
  heroTitle: {
    color: '#ffffff',
    fontSize: 26,
    lineHeight: 34,
    textAlign: 'center',
  },
  heroProgress: {
    width: '100%',
    gap: Spacing.one,
    marginTop: Spacing.two,
  },
  ratingCard: {
    borderRadius: Radius.lg,
    padding: Spacing.three,
    gap: Spacing.two,
  },
  list: {
    gap: Spacing.three,
  },
});
