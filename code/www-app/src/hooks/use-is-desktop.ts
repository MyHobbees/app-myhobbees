import { Platform, useWindowDimensions } from 'react-native';

import { isDesktopWidth } from '@/lib/layout';

export function useIsDesktop(): boolean {
  const { width } = useWindowDimensions();
  return Platform.OS === 'web' && isDesktopWidth(width);
}
