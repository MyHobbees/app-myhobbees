import { useRouter } from 'expo-router';
import { X } from 'lucide-react-native';
import type { ReactNode } from 'react';
import { Pressable, ScrollView, StyleSheet, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { IconButton } from '@/components/ui/icon-button';
import { Radius } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { useTheme } from '@/hooks/use-theme';

type DialogShellProps = {
  title: string;
  children: ReactNode;
};

export function DialogShell({ title, children }: DialogShellProps) {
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
      <View accessibilityViewIsModal role="dialog" style={[styles.dialog, { backgroundColor: theme.background }]}>
        <ScrollView contentContainerStyle={styles.content}>
          <View style={styles.header}>
            <ThemedText type="subtitle" style={styles.title}>
              {title}
            </ThemedText>
            <IconButton icon={X} tone="white" label="Fermer sans publier" onPress={() => router.back()} />
          </View>
          {children}
        </ScrollView>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  backdrop: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    padding: 24,
    backgroundColor: 'rgba(0,0,0,0.5)',
  },
  dialog: {
    width: '100%',
    maxWidth: 680,
    maxHeight: '100%',
    borderRadius: Radius.sheet,
    overflow: 'hidden',
  },
  content: {
    paddingHorizontal: 32,
    paddingVertical: 28,
    gap: 18,
  },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
  },
  title: {
    flex: 1,
  },
});
