import { Children, Fragment, isValidElement, type ReactElement, type ReactNode } from 'react';
import { StyleSheet, View } from 'react-native';

import { Spacing } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';

export function SideColumn({ children }: { children: ReactNode }) {
  return <>{children}</>;
}

type ResponsiveColumnsProps = {
  children: ReactNode;
  sideFirst?: boolean;
  sideWidth?: number;
};

function flatten(nodes: ReactNode): ReactNode[] {
  return Children.toArray(nodes).flatMap((child) =>
    isValidElement(child) && child.type === Fragment
      ? flatten((child as ReactElement<{ children?: ReactNode }>).props.children)
      : [child],
  );
}

export function ResponsiveColumns({ children, sideFirst = false, sideWidth = 360 }: ResponsiveColumnsProps) {
  const desktop = useIsDesktop();
  if (!desktop) return <>{children}</>;

  const main: ReactNode[] = [];
  const side: ReactNode[] = [];
  for (const child of flatten(children)) {
    (isValidElement(child) && child.type === SideColumn ? side : main).push(child);
  }

  const mainColumn = (
    <View key="main" style={styles.main}>
      {main}
    </View>
  );
  const sideColumn = (
    <View key="side" style={[styles.side, { width: sideWidth }]}>
      {side}
    </View>
  );

  return <View style={styles.row}>{sideFirst ? [sideColumn, mainColumn] : [mainColumn, sideColumn]}</View>;
}

const styles = StyleSheet.create({
  row: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: Spacing.five,
    width: '100%',
  },
  main: {
    flex: 1,
    minWidth: 0,
    gap: Spacing.four,
  },
  side: {
    flexShrink: 0,
    gap: Spacing.four,
  },
});
