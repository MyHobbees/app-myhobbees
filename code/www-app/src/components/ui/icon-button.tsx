import type { LucideIcon } from 'lucide-react-native';
import { Pressable, StyleSheet, Text, View, type StyleProp, type ViewStyle } from 'react-native';

import { Control, Fonts, Palette, Radius } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { formatCount } from '@/lib/format';

export type IconButtonTone = 'yellow' | 'blue' | 'white' | 'cream' | 'pink' | 'sky';

type IconButtonProps = {
  icon: LucideIcon;
  label: string;
  onPress?: () => void;
  tone?: IconButtonTone;
  count?: number;
  round?: boolean;
  disabled?: boolean;
  style?: StyleProp<ViewStyle>;
};

type PressState = { pressed: boolean; hovered?: boolean };

export function IconButton({ icon: Icon, label, onPress, tone = 'yellow', count = 0, round, disabled, style }: IconButtonProps) {
  const theme = useTheme();
  const colors = {
    yellow: { rest: theme.primary, hover: theme.primaryHover },
    blue: { rest: theme.secondary, hover: theme.secondaryHover },
    white: { rest: theme.backgroundElement, hover: theme.surfaceYellow },
    cream: { rest: theme.background, hover: theme.surfaceYellow },
    pink: { rest: theme.surfacePink, hover: theme.surfaceYellow },
    sky: { rest: theme.surfaceBlue, hover: theme.secondary },
  }[tone];
  const iconColor = tone === 'yellow' || tone === 'blue' ? Palette.ink : theme.text;

  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={count > 0 ? `${label}, ${count} non lues` : label}
      accessibilityState={{ disabled: Boolean(disabled) }}
      onPress={onPress}
      disabled={disabled}
      style={({ pressed, hovered }: PressState) => [
        styles.base,
        round && styles.round,
        { backgroundColor: hovered || pressed ? colors.hover : colors.rest },
        disabled && styles.disabled,
        style,
      ]}>
      <Icon size={Control.iconSize} color={iconColor} />
      {count > 0 && (
        <View style={styles.badge}>
          <Text style={styles.badgeText}>{formatCount(count)}</Text>
        </View>
      )}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  base: {
    width: Control.height,
    height: Control.height,
    borderRadius: Radius.sm,
    alignItems: 'center',
    justifyContent: 'center',
  },
  round: {
    borderRadius: Radius.full,
  },
  disabled: {
    opacity: Control.disabledOpacity,
  },
  badge: {
    position: 'absolute',
    top: -6,
    right: -6,
    minWidth: 18,
    height: 18,
    borderRadius: Radius.full,
    backgroundColor: Palette.red700,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: 4,
  },
  badgeText: {
    color: Palette.white,
    fontSize: 11,
    lineHeight: 13,
    fontFamily: Fonts.sansSemiBold,
  },
});
