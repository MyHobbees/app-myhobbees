import type { LucideIcon } from 'lucide-react-native';
import { Pressable, StyleSheet, type StyleProp, type ViewStyle } from 'react-native';

import { CommunityColors, CommunityRadius } from '@/constants/community-style';

type Tone = 'yellow' | 'blue' | 'white' | 'cream' | 'sky';

type IconButtonProps = {
  icon: LucideIcon;
  label: string;
  onPress?: () => void;
  tone?: Tone;
  round?: boolean;
  disabled?: boolean;
  style?: StyleProp<ViewStyle>;
};

const fills: Record<Tone, { rest: string; hover: string }> = {
  yellow: { rest: CommunityColors.buttonYellow, hover: CommunityColors.yellow200 },
  blue: { rest: CommunityColors.blue500, hover: CommunityColors.blue100 },
  white: { rest: CommunityColors.white, hover: CommunityColors.yellow200 },
  cream: { rest: CommunityColors.cream, hover: CommunityColors.yellow200 },
  sky: { rest: CommunityColors.blue100, hover: CommunityColors.blue500 },
};

export function IconButton({ icon: Icon, label, onPress, tone = 'yellow', round, disabled, style }: IconButtonProps) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      onPress={onPress}
      disabled={disabled}
      style={({ pressed, hovered }: { pressed: boolean; hovered?: boolean }) => [
        styles.base,
        round && styles.round,
        { backgroundColor: hovered || pressed ? fills[tone].hover : fills[tone].rest },
        disabled && styles.disabled,
        style,
      ]}>
      <Icon size={20} color={CommunityColors.ink} strokeWidth={2} />
    </Pressable>
  );
}

const styles = StyleSheet.create({
  base: {
    width: 40,
    height: 40,
    borderRadius: CommunityRadius.sm,
    alignItems: 'center',
    justifyContent: 'center',
  },
  round: {
    borderRadius: CommunityRadius.pill,
  },
  disabled: {
    opacity: 0.5,
  },
});
