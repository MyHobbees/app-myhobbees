import { useRouter } from 'expo-router';
import { ArrowLeft, X } from 'lucide-react-native';
import type { ReactNode } from 'react';
import { Platform, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { CText } from '@/components/community/c-text';
import { IconButton } from '@/components/community/icon-button';

type TopBarProps = {
  title: string;
  titleSize?: 'h5' | 'h4' | 'title';
  close?: boolean;
  right?: ReactNode;
};

export function TopBar({ title, titleSize = 'h5', close, right }: TopBarProps) {
  const router = useRouter();
  const insets = useSafeAreaInsets();
  const paddingTop = Platform.OS === 'web' ? 16 : insets.top + 8;

  return (
    <View style={[styles.bar, { paddingTop }]}>
      <IconButton
        icon={close ? X : ArrowLeft}
        tone="white"
        label={close ? 'Fermer' : 'Retour'}
        onPress={() => (router.canGoBack() ? router.back() : router.replace('/'))}
      />
      <CText variant={titleSize} style={styles.title} numberOfLines={1}>
        {title}
      </CText>
      {right}
    </View>
  );
}

const styles = StyleSheet.create({
  bar: {
    paddingHorizontal: 16,
    paddingBottom: 10,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
  },
  title: {
    flex: 1,
  },
});
