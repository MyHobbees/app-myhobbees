import { Platform, StyleSheet, Text, type TextProps } from 'react-native';

import { Fonts, Palette, ThemeColor } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';

export type ThemedTextProps = TextProps & {
  type?:
    | 'default'
    | 'title'
    | 'small'
    | 'smallBold'
    | 'subtitle'
    | 'link'
    | 'linkPrimary'
    | 'code'
    | 'display'
    | 'h2'
    | 'h4'
    | 'h5'
    | 'h6'
    | 'defaultBold'
    | 'caption'
    | 'captionBold'
    | 'badge';
  themeColor?: ThemeColor;
  color?: string;
};

export function ThemedText({ style, type = 'default', themeColor, color, ...rest }: ThemedTextProps) {
  const theme = useTheme();

  return (
    <Text
      style={[
        styles.base,
        { color: color ?? theme[themeColor ?? 'text'] },
        type === 'default' && styles.default,
        type === 'title' && styles.title,
        type === 'small' && styles.small,
        type === 'smallBold' && styles.smallBold,
        type === 'subtitle' && styles.subtitle,
        type === 'link' && styles.link,
        type === 'linkPrimary' && styles.linkPrimary,
        type === 'code' && styles.code,
        type === 'display' && styles.display,
        type === 'h2' && styles.h2,
        type === 'h4' && styles.h4,
        type === 'h5' && styles.h5,
        type === 'h6' && styles.h6,
        type === 'defaultBold' && styles.defaultBold,
        type === 'caption' && styles.caption,
        type === 'captionBold' && styles.captionBold,
        type === 'badge' && styles.badge,
        style,
      ]}
      {...rest}
    />
  );
}

const styles = StyleSheet.create({
  base: {
    includeFontPadding: false,
  },
  small: {
    fontSize: 14,
    lineHeight: 20,
    fontFamily: Fonts.sans,
  },
  smallBold: {
    fontSize: 14,
    lineHeight: 20,
    fontFamily: Fonts.sansSemiBold,
  },
  default: {
    fontSize: 16,
    lineHeight: 24,
    fontFamily: Fonts.sans,
  },
  display: {
    fontSize: 64,
    lineHeight: 70,
    fontFamily: Fonts.heading,
  },
  title: {
    fontSize: 48,
    lineHeight: 55,
    fontFamily: Fonts.heading,
  },
  h2: {
    fontSize: 36,
    lineHeight: 43,
    fontFamily: Fonts.heading,
  },
  subtitle: {
    fontSize: 32,
    lineHeight: 38,
    fontFamily: Fonts.heading,
  },
  h4: {
    fontSize: 24,
    lineHeight: 30,
    fontFamily: Fonts.heading,
  },
  h5: {
    fontSize: 18,
    lineHeight: 23,
    fontFamily: Fonts.heading,
  },
  h6: {
    fontSize: 16,
    lineHeight: 21,
    fontFamily: Fonts.heading,
  },
  defaultBold: {
    fontSize: 16,
    lineHeight: 24,
    fontFamily: Fonts.sansSemiBold,
  },
  caption: {
    fontSize: 12,
    lineHeight: 17,
    fontFamily: Fonts.sans,
  },
  captionBold: {
    fontSize: 12,
    lineHeight: 17,
    fontFamily: Fonts.sansSemiBold,
  },
  badge: {
    fontSize: 11,
    lineHeight: 13,
    fontFamily: Fonts.sansSemiBold,
  },
  link: {
    lineHeight: 20,
    fontSize: 14,
    fontFamily: Fonts.sans,
  },
  linkPrimary: {
    lineHeight: 20,
    fontSize: 14,
    fontFamily: Fonts.sans,
    color: Palette.red700,
  },
  code: {
    fontFamily: Fonts.mono,
    fontWeight: Platform.select({ android: 700 }) ?? 500,
    fontSize: 12,
  },
});
