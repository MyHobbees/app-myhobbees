import type { LucideIcon } from 'lucide-react-native';
import { Pressable, StyleSheet, type StyleProp, type ViewStyle } from 'react-native';

import { CText } from '@/components/community/c-text';
import { CommunityColors, CommunityRadius } from '@/constants/community-style';

type PillButtonProps = {
  label: string;
  onPress?: () => void;
  variant?: 'primary' | 'secondary' | 'outline';
  height?: 40 | 48 | 52;
  icon?: LucideIcon;
  disabled?: boolean;
  style?: StyleProp<ViewStyle>;
};

const fills = {
  primary: { rest: CommunityColors.buttonYellow, hover: CommunityColors.yellow200 },
  secondary: { rest: CommunityColors.blue500, hover: CommunityColors.blue100 },
  outline: { rest: CommunityColors.white, hover: CommunityColors.yellow200 },
} as const;

export function PillButton({ label, onPress, variant = 'primary', height = 40, icon: Icon, disabled, style }: PillButtonProps) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ disabled: !!disabled }}
      onPress={onPress}
      disabled={disabled}
      style={({ pressed, hovered }: { pressed: boolean; hovered?: boolean }) => [
        styles.base,
        {
          height,
          backgroundColor: hovered || pressed ? fills[variant].hover : fills[variant].rest,
          borderColor: variant === 'outline' ? CommunityColors.yellow500 : 'transparent',
        },
        disabled && styles.disabled,
        style,
      ]}>
      {Icon ? <Icon size={height >= 48 ? 18 : 16} color={CommunityColors.ink} strokeWidth={2} /> : null}
      <CText variant={height >= 48 ? 'bodyStrong' : 'smallStrong'}>{label}</CText>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  base: {
    minWidth: 100,
    paddingHorizontal: 20,
    borderRadius: CommunityRadius.pill,
    borderWidth: 1,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 8,
  },
  disabled: {
    opacity: 0.5,
  },
});
