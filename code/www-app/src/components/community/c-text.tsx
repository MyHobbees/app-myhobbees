import { Text, type TextProps } from 'react-native';

import { CommunityColors, CommunityText, type CommunityTextVariant } from '@/constants/community-style';

type CTextProps = TextProps & {
  variant?: CommunityTextVariant;
  color?: string;
};

export function CText({ variant = 'small', color = CommunityColors.ink, style, ...rest }: CTextProps) {
  return <Text style={[CommunityText[variant], { color, includeFontPadding: false }, style]} {...rest} />;
}
