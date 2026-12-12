import { StyleSheet, View } from 'react-native';

import { CText } from '@/components/community/c-text';
import { CommunityRadius, CommunityTagTones } from '@/constants/community-style';
import type { TagTone } from '@/lib/community';

export function TagBadge({ label, tone }: { label: string; tone: TagTone }) {
  const colors = CommunityTagTones[tone];
  return (
    <View style={[styles.badge, { backgroundColor: colors.background }]}>
      <CText variant="badge" color={colors.color} numberOfLines={1}>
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
