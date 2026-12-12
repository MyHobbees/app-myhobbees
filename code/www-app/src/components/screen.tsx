import { Platform, ScrollView, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { BottomTabInset, MaxContentWidth, Spacing } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { useTheme } from '@/hooks/use-theme';
import { DESKTOP_MAX_WIDTH } from '@/lib/layout';

type ScreenProps = {
  children: React.ReactNode;
  withTabInset?: boolean;
  background?: 'cream' | 'pink' | 'blue';
};

export function Screen({ children, withTabInset = true, background = 'cream' }: ScreenProps) {
  const theme = useTheme();
  const insets = useSafeAreaInsets();
  const desktop = useIsDesktop();

  const nativeInsets = withTabInset && Platform.OS === 'ios';
  const paddingTop = desktop ? 40 : nativeInsets ? Spacing.three : insets.top + Spacing.three;
  const paddingBottom = nativeInsets
    ? Spacing.five
    : (withTabInset ? BottomTabInset : 0) + insets.bottom + Spacing.five;
  const backgroundColor = { cream: theme.background, pink: theme.surfacePink, blue: theme.surfaceBlue }[background];

  return (
    <ScrollView
      style={{ backgroundColor }}
      contentContainerStyle={[styles.content, desktop && styles.contentDesktop, { paddingTop, paddingBottom }]}>
      <View style={[styles.inner, desktop && styles.innerDesktop]}>{children}</View>
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  content: {
    paddingHorizontal: 20,
    alignItems: 'center',
  },
  contentDesktop: {
    paddingHorizontal: 24,
  },
  innerDesktop: {
    maxWidth: DESKTOP_MAX_WIDTH,
    gap: 28,
  },
  inner: {
    width: '100%',
    maxWidth: MaxContentWidth,
    gap: Spacing.three,
  },
});
