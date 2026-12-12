import { Pressable, StyleSheet, View } from 'react-native';

import { CommunityColors, CommunityRadius } from '@/constants/community-style';

type ToggleSwitchProps = {
  value: boolean;
  onValueChange: (value: boolean) => void;
  label: string;
  disabled?: boolean;
};

export function ToggleSwitch({ value, onValueChange, label, disabled }: ToggleSwitchProps) {
  return (
    <Pressable
      accessibilityRole="switch"
      accessibilityLabel={label}
      accessibilityState={{ checked: value, disabled: !!disabled }}
      disabled={disabled}
      onPress={() => onValueChange(!value)}
      style={[
        styles.track,
        { backgroundColor: value ? CommunityColors.green500 : CommunityColors.brown300, alignItems: value ? 'flex-end' : 'flex-start' },
        disabled && styles.disabled,
      ]}>
      <View style={styles.knob} />
    </Pressable>
  );
}

const styles = StyleSheet.create({
  track: {
    width: 52,
    height: 32,
    padding: 3,
    borderRadius: CommunityRadius.pill,
    justifyContent: 'center',
    flexShrink: 0,
  },
  knob: {
    width: 26,
    height: 26,
    borderRadius: CommunityRadius.pill,
    backgroundColor: CommunityColors.white,
  },
  disabled: {
    opacity: 0.5,
  },
});
