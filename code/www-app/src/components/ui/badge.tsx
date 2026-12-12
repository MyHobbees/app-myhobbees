import { StyleSheet, View, type StyleProp, type ViewStyle } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { Control, Palette, Radius, Tones, type ToneName } from '@/constants/theme';

export type BadgeTone = ToneName | 'redOnWhite';

type BadgeProps = {
  label: string;
  tone?: BadgeTone;
  style?: StyleProp<ViewStyle>;
};

const colors: Record<BadgeTone, { background: string; text: string }> = {
  pink: { background: Tones.pink.badgeBackground, text: Tones.pink.badgeText },
  blue: { background: Tones.blue.badgeBackground, text: Tones.blue.badgeText },
  yellow: { background: Tones.yellow.badgeBackground, text: Tones.yellow.badgeText },
  green: { background: Tones.green.badgeBackground, text: Tones.green.badgeText },
  redOnWhite: { background: Palette.pink100, text: Palette.red500 },
};

export function Badge({ label, tone = 'blue', style }: BadgeProps) {
  const palette = colors[tone];

  return (
    <View style={[styles.badge, { backgroundColor: palette.background }, style]}>
      <ThemedText type="badge" style={{ color: palette.text }} numberOfLines={1}>
        {label}
      </ThemedText>
    </View>
  );
}

const styles = StyleSheet.create({
  badge: {
    height: Control.badgeHeight,
    paddingHorizontal: 8,
    borderRadius: Radius.full,
    justifyContent: 'center',
    alignSelf: 'flex-start',
  },
});
