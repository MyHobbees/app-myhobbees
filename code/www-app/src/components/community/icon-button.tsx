import type { LucideIcon } from 'lucide-react-native';
import { Pressable, StyleSheet, View, type StyleProp, type ViewStyle } from 'react-native';

import { CText } from '@/components/community/c-text';
import { CommunityColors, CommunityRadius } from '@/constants/community-style';

type Tone = 'yellow' | 'blue' | 'white' | 'cream' | 'sky';

type IconButtonProps = {
  icon: LucideIcon;
  label: string;
  onPress?: () => void;
  tone?: Tone;
  round?: boolean;
  disabled?: boolean;
  badgeCount?: number;
  style?: StyleProp<ViewStyle>;
};

const fills: Record<Tone, { rest: string; hover: string }> = {
  yellow: { rest: CommunityColors.buttonYellow, hover: CommunityColors.yellow200 },
  blue: { rest: CommunityColors.blue500, hover: CommunityColors.blue100 },
  white: { rest: CommunityColors.white, hover: CommunityColors.yellow200 },
  cream: { rest: CommunityColors.cream, hover: CommunityColors.yellow200 },
  sky: { rest: CommunityColors.blue100, hover: CommunityColors.blue500 },
};

export function IconButton({ icon: Icon, label, onPress, tone = 'yellow', round, disabled, badgeCount, style }: IconButtonProps) {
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
      {badgeCount ? (
        <View style={styles.badge}>
          <CText variant="badge" color={CommunityColors.white}>
            {badgeCount > 9 ? '9+' : badgeCount}
          </CText>
        </View>
      ) : null}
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
  badge: {
    position: 'absolute',
    top: -4,
    right: -4,
    minWidth: 18,
    height: 18,
    borderRadius: CommunityRadius.pill,
    paddingHorizontal: 4,
    backgroundColor: CommunityColors.red700,
    alignItems: 'center',
    justifyContent: 'center',
  },
});
