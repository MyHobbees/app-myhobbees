import type { LucideIcon } from 'lucide-react-native';
import { Pressable, StyleSheet, type StyleProp, type ViewStyle } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { Control, Radius } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';

type AppButtonProps = {
  label: string;
  onPress?: () => void;
  variant?: 'primary' | 'secondary' | 'outline' | 'ghost';
  disabled?: boolean;
  small?: boolean;
  size?: 'md' | 'lg' | 'xl';
  icon?: LucideIcon;
  fillIcon?: boolean;
  style?: StyleProp<ViewStyle>;
};

type PressState = { pressed: boolean; hovered?: boolean };

export function AppButton({
  label,
  onPress,
  variant = 'primary',
  disabled,
  small,
  size = 'md',
  icon: Icon,
  fillIcon,
  style,
}: AppButtonProps) {
  const theme = useTheme();

  const rest =
    variant === 'primary' ? theme.primary : variant === 'secondary' ? theme.secondary : theme.backgroundElement;
  const hover =
    variant === 'primary'
      ? theme.primaryHover
      : variant === 'secondary'
        ? theme.secondaryHover
        : theme.surfaceYellow;
  const filled = variant === 'primary' || variant === 'secondary';
  const labelColor = filled ? theme.onPrimary : theme.text;

  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ disabled: Boolean(disabled) }}
      onPress={onPress}
      disabled={disabled}
      style={({ pressed, hovered }: PressState) => [
        styles.base,
        small && styles.small,
        size !== 'md' && { minHeight: size === 'lg' ? 48 : 52 },
        {
          backgroundColor: hovered || pressed ? hover : variant === 'ghost' ? 'transparent' : rest,
          borderColor: variant === 'outline' || variant === 'ghost' ? theme.outline : 'transparent',
        },
        disabled && styles.disabled,
        style,
      ]}>
      {Icon && <Icon size={size === 'md' ? Control.buttonIconSize : 18} color={labelColor} fill={fillIcon ? labelColor : 'none'} />}
      <ThemedText type={size === 'md' ? 'small' : 'defaultBold'} style={{ color: labelColor }}>
        {label}
      </ThemedText>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  base: {
    minHeight: Control.height,
    minWidth: Control.minWidth,
    paddingHorizontal: 16,
    borderRadius: Radius.full,
    borderWidth: 1,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 8,
  },
  small: {
    minWidth: 0,
    paddingHorizontal: 12,
  },
  disabled: {
    opacity: Control.disabledOpacity,
  },
});
