import { Fonts, Palette, Radius, Tones } from '@/constants/theme';

export const CommunityColors = {
  ...Palette,
  backdrop: 'rgba(0,0,0,0.5)',
} as const;

export const CommunityFonts = {
  display: Fonts.heading,
  body: Fonts.sans,
  bodyStrong: Fonts.sansSemiBold,
} as const;

export const CommunityRadius = {
  sm: Radius.sm,
  input: Radius.md,
  card: Radius.card,
  cardLg: Radius.xl,
  sheet: 28,
  pill: Radius.full,
} as const;

export const CommunityButtonSize = {
  large: { height: 48 },
  floating: { height: 52, paddingHorizontal: 20 },
} as const;

export const CommunitySkyFill = { backgroundColor: Palette.blue100 } as const;

export const CommunityText = {
  h1: { fontFamily: CommunityFonts.display, fontSize: 48, lineHeight: 55 },
  h3: { fontFamily: CommunityFonts.display, fontSize: 32, lineHeight: 38 },
  h4: { fontFamily: CommunityFonts.display, fontSize: 24, lineHeight: 30 },
  h5: { fontFamily: CommunityFonts.display, fontSize: 18, lineHeight: 23 },
  title: { fontFamily: CommunityFonts.display, fontSize: 16, lineHeight: 21 },
  body: { fontFamily: CommunityFonts.body, fontSize: 16, lineHeight: 24 },
  bodyStrong: { fontFamily: CommunityFonts.bodyStrong, fontSize: 16, lineHeight: 24 },
  small: { fontFamily: CommunityFonts.body, fontSize: 14, lineHeight: 20 },
  smallStrong: { fontFamily: CommunityFonts.bodyStrong, fontSize: 14, lineHeight: 20 },
  caption: { fontFamily: CommunityFonts.body, fontSize: 12, lineHeight: 17 },
  captionStrong: { fontFamily: CommunityFonts.bodyStrong, fontSize: 12, lineHeight: 17 },
  badge: { fontFamily: CommunityFonts.bodyStrong, fontSize: 11, lineHeight: 13 },
} as const;

export type CommunityTextVariant = keyof typeof CommunityText;

export const CommunityAccents = {
  pink: Tones.pink.fill,
  blue: Tones.blue.fill,
  yellow: Tones.yellow.fill,
  green: Tones.green.fill,
} as const;
