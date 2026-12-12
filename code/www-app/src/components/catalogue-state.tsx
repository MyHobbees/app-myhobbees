import { Linking, StyleSheet, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { AppButton } from '@/components/ui/app-button';
import { Spacing } from '@/constants/theme';

const SHOP_URL = process.env.EXPO_PUBLIC_SHOP_URL ?? 'https://www.myhobbees.com';

export function CatalogueLoading() {
  return (
    <View style={styles.block}>
      <ThemedText type="small" themeColor="textSecondary">
        Chargement…
      </ThemedText>
    </View>
  );
}

export function CatalogueError({ message, onRetry }: { message?: string | null; onRetry: () => void }) {
  return (
    <View style={styles.block}>
      <ThemedText type="smallBold">Oups, le catalogue est injoignable</ThemedText>
      {message ? (
        <ThemedText type="small" themeColor="textSecondary">
          {message}
        </ThemedText>
      ) : null}
      <AppButton label="Réessayer" onPress={onRetry} />
    </View>
  );
}

export function CatalogueEmpty({ message }: { message: string }) {
  return (
    <View style={styles.block}>
      <ThemedText type="small" themeColor="textSecondary">
        {message}
      </ThemedText>
    </View>
  );
}

export function CatalogueLocked() {
  return (
    <View style={styles.block}>
      <ThemedText type="subtitle">Débloque le catalogue 🔒</ThemedText>
      <ThemedText type="small" themeColor="textSecondary">
        Commande une box pour accéder à tous les tutoriels vidéo.
      </ThemedText>
      <AppButton label="Découvrir les box" onPress={() => void Linking.openURL(SHOP_URL)} />
    </View>
  );
}

const styles = StyleSheet.create({
  block: {
    gap: Spacing.three,
    paddingVertical: Spacing.four,
    alignItems: 'flex-start',
  },
});
