import { Image } from 'expo-image';
import { View } from 'react-native';

import { CText } from '@/components/community/c-text';
import { CommunityAccents, CommunityColors, CommunityFonts, CommunityRadius } from '@/constants/community-style';
import { initialsOf } from '@/lib/avatar';
import { accentKeyFor } from '@/lib/community';

type InitialsAvatarProps = {
  name: string;
  seed?: string;
  size?: number;
  uri?: string | null;
  color?: string;
};

export function InitialsAvatar({ name, seed, size = 36, uri, color }: InitialsAvatarProps) {
  if (uri) return <Image source={{ uri }} style={{ width: size, height: size, borderRadius: CommunityRadius.pill }} />;

  return (
    <View
      accessibilityElementsHidden
      importantForAccessibility="no-hide-descendants"
      style={{
        width: size,
        height: size,
        borderRadius: CommunityRadius.pill,
        backgroundColor: color ?? CommunityAccents[accentKeyFor(seed ?? name)],
        alignItems: 'center',
        justifyContent: 'center',
        flexShrink: 0,
      }}>
      <CText
        color={CommunityColors.ink}
        style={{ fontFamily: size >= 80 ? CommunityFonts.display : CommunityFonts.bodyStrong, fontSize: Math.round(size * (size >= 80 ? 0.37 : 0.38)), lineHeight: Math.round(size * 0.45) }}>
        {initialsOf(name)}
      </CText>
    </View>
  );
}
