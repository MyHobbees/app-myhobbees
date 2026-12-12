import { Pressable, StyleSheet, View, type StyleProp, type ViewStyle } from 'react-native';

import { Radius, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';

type CardProps = {
  tone?: 'white' | 'yellow' | 'blue' | 'pink' | 'cream';
  radius?: number;
  padding?: number;
  onPress?: () => void;
  style?: StyleProp<ViewStyle>;
  children: React.ReactNode;
};

export function Card({ tone = 'white', radius = Radius.lg, padding = Spacing.three, onPress, style, children }: CardProps) {
  const theme = useTheme();
  const background = {
    white: theme.backgroundElement,
    yellow: theme.surfaceYellow,
    blue: theme.surfaceBlue,
    pink: theme.surfacePink,
    cream: theme.background,
  }[tone];
  const base = { backgroundColor: background, borderRadius: radius, ...(padding > 0 && { padding }) };

  if (!onPress) return <View style={[base, style]}>{children}</View>;

  return (
    <Pressable
      accessibilityRole="button"
      onPress={onPress}
      style={({ pressed }) => [base, pressed && styles.pressed, style]}>
      {children}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  pressed: {
    opacity: 0.9,
  },
});
