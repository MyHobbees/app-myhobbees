import { Pressable, StyleSheet } from 'react-native';

import { CText } from '@/components/community/c-text';
import { CommunityColors, CommunityRadius } from '@/constants/community-style';

type FilterChipProps = {
  label: string;
  selected?: boolean;
  onPress?: () => void;
};

export function FilterChip({ label, selected, onPress }: FilterChipProps) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ selected: !!selected }}
      onPress={onPress}
      style={[
        styles.chip,
        selected ? styles.selected : styles.idle,
      ]}>
      <CText variant={selected ? 'smallStrong' : 'small'}>{label}</CText>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  chip: {
    height: 36,
    paddingHorizontal: 14,
    borderRadius: CommunityRadius.pill,
    borderWidth: 1,
    alignItems: 'center',
    justifyContent: 'center',
    flexShrink: 0,
  },
  selected: {
    backgroundColor: CommunityColors.buttonYellow,
    borderColor: CommunityColors.buttonYellow,
  },
  idle: {
    backgroundColor: CommunityColors.white,
    borderColor: CommunityColors.yellow500,
  },
});
