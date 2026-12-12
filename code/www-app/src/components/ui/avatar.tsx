import { Image } from 'expo-image';
import { View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { Fonts, Palette, Radius, Tones } from '@/constants/theme';
import { initialsOf } from '@/lib/avatar';
import { accentKeyFor } from '@/lib/community';

type AvatarProps = {
  name: string;
  seed?: string;
  size?: number;
  uri?: string | null;
  color?: string;
};

export function Avatar({ name, seed, size = 36, uri, color }: AvatarProps) {
  if (uri) return <Image source={{ uri }} style={{ width: size, height: size, borderRadius: Radius.full }} />;

  const large = size >= 80;

  return (
    <View
      accessibilityElementsHidden
      importantForAccessibility="no-hide-descendants"
      style={{
        width: size,
        height: size,
        borderRadius: Radius.full,
        backgroundColor: color ?? Tones[accentKeyFor(seed ?? name)].fill,
        alignItems: 'center',
        justifyContent: 'center',
        flexShrink: 0,
      }}>
      <ThemedText
        color={Palette.ink}
        style={{
          fontFamily: large ? Fonts.heading : Fonts.sansSemiBold,
          fontSize: Math.round(size * (large ? 0.37 : 0.38)),
          lineHeight: Math.round(size * 0.45),
        }}>
        {initialsOf(name)}
      </ThemedText>
    </View>
  );
}
