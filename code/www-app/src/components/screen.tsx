import { Platform, ScrollView, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { DesktopNav } from '@/components/desktop-top-bar';
import { BottomTabInset, MaxContentWidth, Spacing } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { useTheme } from '@/hooks/use-theme';
import { DESKTOP_MAX_WIDTH } from '@/lib/layout';

type ScreenProps = {
  children: React.ReactNode;
  withTabInset?: boolean;
  background?: 'cream' | 'pink' | 'blue';
  header?: React.ReactNode;
  topNav?: boolean;
};

export function Screen({ children, withTabInset = true, background = 'cream', header, topNav }: ScreenProps) {
  const theme = useTheme();
  const insets = useSafeAreaInsets();
  const desktop = useIsDesktop();

  const nativeInsets = withTabInset && Platform.OS === 'ios';
  const bandHeader = Boolean(header) && !desktop;
  const paddingTop = desktop ? 40 : bandHeader ? Spacing.three : nativeInsets ? Spacing.three : insets.top + Spacing.three;
  const paddingBottom = nativeInsets
    ? Spacing.five
    : (withTabInset ? BottomTabInset : 0) + insets.bottom + Spacing.five;
  const backgroundColor = { cream: theme.background, pink: theme.surfacePink, blue: theme.surfaceBlue }[background];

  const scroll = (
    <ScrollView
      style={{ backgroundColor }}
      contentContainerStyle={[styles.content, desktop && styles.contentDesktop, { paddingTop, paddingBottom }]}>
      <View style={[styles.inner, desktop && styles.innerDesktop]}>
        {desktop ? header : null}
        {children}
      </View>
    </ScrollView>
  );

  if (desktop && topNav) {
    return (
      <View style={[styles.root, { backgroundColor }]}>
        <DesktopNav />
        {scroll}
      </View>
    );
  }

  if (!bandHeader) return scroll;

  return (
    <View style={[styles.root, { backgroundColor }]}>
      <View style={[styles.band, { backgroundColor: theme.background, paddingTop: Math.max(insets.top, Spacing.three) + Spacing.two }]}>
        {header}
      </View>
      {scroll}
    </View>
  );
}

const styles = StyleSheet.create({
  root: {
    flex: 1,
  },
  band: {
    paddingHorizontal: 20,
    paddingBottom: Spacing.three,
    gap: 12,
  },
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
