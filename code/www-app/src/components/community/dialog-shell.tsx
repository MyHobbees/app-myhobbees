import { useRouter } from 'expo-router';
import { X } from 'lucide-react-native';
import type { ReactNode } from 'react';
import { Pressable, ScrollView, StyleSheet, View } from 'react-native';

import { CText } from '@/components/community/c-text';
import { IconButton } from '@/components/community/icon-button';
import { CommunityColors, CommunityRadius } from '@/constants/community-style';
import { useIsDesktop } from '@/hooks/use-is-desktop';

type DialogShellProps = {
  title: string;
  children: ReactNode;
};

export function DialogShell({ title, children }: DialogShellProps) {
  const router = useRouter();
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
      <View accessibilityViewIsModal role="dialog" style={styles.dialog}>
        <ScrollView contentContainerStyle={styles.content}>
          <View style={styles.header}>
            <CText variant="h3" style={styles.title}>
              {title}
            </CText>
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
    backgroundColor: CommunityColors.backdrop,
  },
  dialog: {
    width: '100%',
    maxWidth: 680,
    maxHeight: '100%',
    borderRadius: CommunityRadius.sheet,
    backgroundColor: CommunityColors.cream,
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
