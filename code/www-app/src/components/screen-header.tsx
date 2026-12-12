import { StyleSheet, View } from 'react-native';

import { NotificationsBell } from '@/components/notifications-bell';
import { ThemedText } from '@/components/themed-text';
import { Spacing } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';

type ScreenHeaderProps = {
  title: string;
  subtitle?: string;
};

export function ScreenHeader({ title, subtitle }: ScreenHeaderProps) {
  const desktop = useIsDesktop();

  return (
    <View style={styles.row}>
      <View style={styles.titles}>
        <ThemedText type={desktop ? 'title' : 'h4'} accessibilityRole="header">
          {title}
        </ThemedText>
        {subtitle && <ThemedText type={desktop ? 'default' : 'small'}>{subtitle}</ThemedText>}
      </View>
      {!desktop && <NotificationsBell />}
    </View>
  );
}

const styles = StyleSheet.create({
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: Spacing.three,
  },
  titles: {
    flex: 1,
    gap: 2,
  },
});
