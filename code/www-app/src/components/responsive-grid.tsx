import { useState, type ReactNode } from 'react';
import { StyleSheet, View } from 'react-native';

import { Spacing } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { DESKTOP_GRID_COLUMNS, gridItemWidth } from '@/lib/layout';

type ResponsiveGridProps = {
  children: ReactNode[];
  gap?: number;
  columns?: number;
};

export function ResponsiveGrid({ children, gap = Spacing.three, columns = DESKTOP_GRID_COLUMNS }: ResponsiveGridProps) {
  const desktop = useIsDesktop();
  const [width, setWidth] = useState(0);

  if (!desktop) return <View style={{ gap }}>{children}</View>;

  const itemWidth = gridItemWidth(width, columns, gap);
  return (
    <View style={[styles.grid, { gap }]} onLayout={(e) => setWidth(e.nativeEvent.layout.width)}>
      {width > 0 &&
        children.map((child, index) => (
          <View key={index} style={{ width: itemWidth }}>
            {child}
          </View>
        ))}
    </View>
  );
}

const styles = StyleSheet.create({
  grid: {
    flexDirection: 'row',
    flexWrap: 'wrap',
  },
});
