import { Pressable, StyleSheet } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { Control, Radius } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';

type ChipProps = {
  label: string;
  emoji?: string;
  selected?: boolean;
  onPress?: () => void;
};

type PressState = { pressed: boolean; hovered?: boolean };

export function Chip({ label, emoji, selected, onPress }: ChipProps) {
  const theme = useTheme();
  const content = emoji ? `${emoji} ${label}` : label;

  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ selected: Boolean(selected) }}
      onPress={onPress}
      style={({ pressed, hovered }: PressState) => [
        styles.chip,
        {
          backgroundColor: selected ? theme.primary : hovered || pressed ? theme.surfaceYellow : theme.backgroundElement,
          borderColor: selected ? theme.primary : theme.outline,
        },
      ]}>
      <ThemedText type={selected ? 'smallBold' : 'small'} style={{ color: selected ? theme.onPrimary : theme.text }}>
        {content}
      </ThemedText>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  chip: {
    height: Control.chipHeight,
    paddingHorizontal: 14,
    borderRadius: Radius.full,
    borderWidth: 1,
    justifyContent: 'center',
    flexShrink: 0,
  },
});
