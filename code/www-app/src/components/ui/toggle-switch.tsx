import { Pressable, StyleSheet, View } from 'react-native';

import { Palette, Radius } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';

type ToggleSwitchProps = {
  value: boolean;
  onValueChange: (value: boolean) => void;
  label: string;
  disabled?: boolean;
};

export function ToggleSwitch({ value, onValueChange, label, disabled }: ToggleSwitchProps) {
  const theme = useTheme();

  return (
    <Pressable
      accessibilityRole="switch"
      accessibilityLabel={label}
      accessibilityState={{ checked: value, disabled: Boolean(disabled) }}
      disabled={disabled}
      onPress={() => onValueChange(!value)}
      style={[
        styles.track,
        { backgroundColor: value ? theme.fill : Palette.brown300, alignItems: value ? 'flex-end' : 'flex-start' },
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
    borderRadius: Radius.full,
    justifyContent: 'center',
    flexShrink: 0,
  },
  knob: {
    width: 26,
    height: 26,
    borderRadius: Radius.full,
    backgroundColor: Palette.white,
  },
  disabled: {
    opacity: 0.5,
  },
});
