import { useFocusEffect, useRouter } from 'expo-router';
import { Package } from 'lucide-react-native';
import { useCallback } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { Card } from '@/components/ui/card';
import { Control, Palette, Radius } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { formatShipmentDate } from '@/lib/shipments';
import { themeById } from '@/lib/theme-style';
import { useShipments } from '@/stores/use-shipments-store';

export function NextBoxCard() {
  const router = useRouter();
  const theme = useTheme();
  const { data, load } = useShipments();
  useFocusEffect(
    useCallback(() => {
      void load();
    }, [load]),
  );
  const next = data?.nextShipment;
  if (!next) return null;

  const boxTheme = next.box ? themeById(next.box.theme) : null;
  const title = next.box ? `${boxTheme?.name} · Niveau ${next.box.level}` : 'Ta prochaine box';

  return (
    <Card tone="blue" padding={16} style={styles.card}>
      <View style={styles.icon}>
        <Package size={22} color={Palette.ink} />
      </View>
      <View style={styles.texts}>
        <ThemedText type="captionBold" style={{ color: theme.onSurfaceBlue }}>
          TA PROCHAINE BOX
        </ThemedText>
        <ThemedText type="h5">{title}</ThemedText>
        <ThemedText type="small">Expédition prévue le {formatShipmentDate(next.date)}</ThemedText>
        <Pressable accessibilityRole="link" onPress={() => router.push('/profil')} hitSlop={8} style={styles.link}>
          <ThemedText type="small" style={[styles.linkText, { color: theme.brandDeep }]}>
            {next.canChange ? 'Modifier la difficulté' : 'Voir mes expéditions'}
          </ThemedText>
        </Pressable>
      </View>
    </Card>
  );
}

const styles = StyleSheet.create({
  card: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: 12,
  },
  icon: {
    width: Control.height,
    height: Control.height,
    borderRadius: Radius.md,
    backgroundColor: Palette.white,
    alignItems: 'center',
    justifyContent: 'center',
  },
  texts: {
    flex: 1,
    gap: 4,
  },
  link: {
    alignSelf: 'flex-start',
    marginTop: 4,
  },
  linkText: {
    textDecorationLine: 'underline',
  },
});
