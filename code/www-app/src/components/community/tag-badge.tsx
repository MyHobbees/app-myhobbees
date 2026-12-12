import { StyleSheet, View } from 'react-native';

import { CText } from '@/components/community/c-text';
import { CommunityRadius } from '@/constants/community-style';
import { Tones } from '@/constants/theme';
import type { TagTone } from '@/lib/community';

export function TagBadge({ label, tone }: { label: string; tone: TagTone }) {
  const colors = Tones[tone];
  return (
    <View style={[styles.badge, { backgroundColor: colors.badgeBackground }]}>
      <CText variant="badge" color={colors.badgeText} numberOfLines={1}>
        {label}
      </CText>
    </View>
  );
}

const styles = StyleSheet.create({
  badge: {
    height: 20,
    paddingHorizontal: 8,
    borderRadius: CommunityRadius.pill,
    alignItems: 'center',
    justifyContent: 'center',
    alignSelf: 'flex-start',
    flexShrink: 1,
  },
});
