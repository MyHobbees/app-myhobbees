export const CommunityColors = {
  ink: '#000000',
  white: '#FFFFFF',
  cream: '#FEF6E3',
  buttonYellow: '#FBBD50',
  yellow700: '#9E821D',
  yellow500: '#F9C74F',
  yellow200: '#FFE29A',
  yellow100: '#FEECBA',
  blue700: '#28656F',
  blue500: '#6FB6BF',
  blue100: '#D5F5F9',
  red700: '#B22442',
  red500: '#EF476F',
  red200: '#FBA2B9',
  pink500: '#FCBFB7',
  pink100: '#FCE6E2',
  green500: '#4E6E58',
  green200: '#A3D9B1',
  brown700: '#473725',
  brown300: '#BC7A39',
  backdrop: 'rgba(0,0,0,0.5)',
} as const;

export const CommunityFonts = {
  display: 'Fredoka_600SemiBold',
  body: 'Hind_400Regular',
  bodyMedium: 'Hind_500Medium',
  bodyStrong: 'Hind_700Bold',
} as const;

export const CommunityRadius = {
  sm: 4,
  input: 12,
  card: 16,
  cardLg: 24,
  sheet: 28,
  pill: 9999,
} as const;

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
  pink: CommunityColors.pink500,
  blue: CommunityColors.blue500,
  yellow: CommunityColors.yellow500,
  green: CommunityColors.green200,
} as const;

export const CommunityTagTones = {
  red: { background: CommunityColors.pink100, color: CommunityColors.red700 },
  blue: { background: CommunityColors.blue100, color: CommunityColors.blue700 },
  yellow: { background: CommunityColors.yellow100, color: CommunityColors.brown700 },
} as const;
