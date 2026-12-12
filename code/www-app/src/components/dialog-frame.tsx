import { useRouter } from 'expo-router';
import { X } from 'lucide-react-native';
import type { ReactNode } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { Radius, Spacing } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { useTheme } from '@/hooks/use-theme';

type DialogFrameProps = {
  title: string;
  children: ReactNode;
};

export function DialogFrame({ title, children }: DialogFrameProps) {
  const router = useRouter();
  const theme = useTheme();
  const desktop = useIsDesktop();

  if (!desktop) return <>{children}</>;

  return (
    <View style={styles.backdrop}>
      <Pressable
        accessibilityLabel="Fermer"
        onPress={() => router.back()}
        style={StyleSheet.absoluteFill}
        tabIndex={-1}
      />
      <View
        accessibilityViewIsModal
        role="dialog"
        style={[styles.dialog, { backgroundColor: theme.background }]}>
        <View style={[styles.header, { borderBottomColor: theme.hairline }]}>
          <ThemedText type="smallBold" style={styles.title}>
            {title}
          </ThemedText>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="Fermer"
            onPress={() => router.back()}
            style={({ pressed }) => [styles.close, pressed && styles.pressed]}>
            <X size={20} color={theme.text} />
          </Pressable>
        </View>
        <View style={styles.body}>{children}</View>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  backdrop: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    padding: Spacing.four,
    backgroundColor: 'rgba(0,0,0,0.55)',
  },
  dialog: {
    width: '100%',
    maxWidth: 640,
    maxHeight: '90%',
    borderRadius: Radius.xl,
    overflow: 'hidden',
  },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: Spacing.four,
    paddingVertical: Spacing.three,
    borderBottomWidth: 1,
  },
  title: {
    fontSize: 18,
  },
  close: {
    width: 36,
    height: 36,
    borderRadius: Radius.full,
    alignItems: 'center',
    justifyContent: 'center',
  },
  pressed: {
    opacity: 0.7,
  },
  body: {
    flexShrink: 1,
  },
});
