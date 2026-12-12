/**
 * Below are the colors that are used in the app. The colors are defined in the light and dark mode.
 * There are many other ways to style your app. For example, [Nativewind](https://www.nativewind.dev/), [Tamagui](https://tamagui.dev/), [unistyles](https://reactnativeunistyles.vercel.app), etc.
 */

import '@/global.css';

import { Platform } from 'react-native';

export const Palette = {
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
  pink700: '#D37164',
  pink500: '#FCBFB7',
  pink100: '#FCE6E2',
  green700: '#374B3F',
  green500: '#4E6E58',
  green200: '#A3D9B1',
  brown700: '#473725',
  brown500: '#6D4D2E',
  brown300: '#BC7A39',
  cream: '#FEF6E3',
  buttonYellow: '#FBBD50',
  ink: '#000000',
  white: '#FFFFFF',
} as const;

export const Colors = {
  light: {
    text: Palette.ink,
    background: Palette.cream,
    backgroundElement: Palette.white,
    backgroundSelected: Palette.pink100,
    textSecondary: Palette.brown500,
    heading: Palette.ink,
    hairline: Palette.pink100,
    border: Palette.pink500,
    brand: Palette.red500,
    brandDeep: Palette.red700,
    brandSoft: Palette.pink100,
    brandSoftText: Palette.red700,
    primary: Palette.buttonYellow,
    primaryHover: Palette.yellow200,
    onPrimary: Palette.ink,
    secondary: Palette.blue500,
    secondaryHover: Palette.blue100,
    onSecondary: Palette.ink,
    success: Palette.green500,
    successSoft: Palette.green200,
    warning: Palette.yellow700,
    gold: Palette.yellow500,
    outline: Palette.yellow500,
    surfaceYellow: Palette.yellow100,
    surfaceBlue: Palette.blue100,
    surfacePink: Palette.pink100,
    onSurfaceBlue: Palette.blue700,
    track: Palette.white,
    fill: Palette.green500,
  },
  dark: {
    text: '#F6EFDF',
    background: '#1E170E',
    backgroundElement: '#2A2114',
    backgroundSelected: '#372C1B',
    textSecondary: '#BCAB8C',
    heading: '#F6EFDF',
    hairline: '#372C1B',
    border: '#4A3A24',
    brand: '#F0688A',
    brandDeep: '#EF476F',
    brandSoft: '#3F2430',
    brandSoftText: '#F5A0B6',
    primary: Palette.buttonYellow,
    primaryHover: Palette.yellow200,
    onPrimary: Palette.ink,
    secondary: Palette.blue500,
    secondaryHover: Palette.blue100,
    onSecondary: Palette.ink,
    success: '#8FBFA0',
    successSoft: '#3A5445',
    warning: Palette.yellow500,
    gold: Palette.yellow500,
    outline: Palette.yellow500,
    surfaceYellow: '#3B2F16',
    surfaceBlue: '#1F3A40',
    surfacePink: '#3F2430',
    onSurfaceBlue: '#9ED3DB',
    track: '#372C1B',
    fill: '#8FBFA0',
  },
} as const;

export type ToneName = 'pink' | 'blue' | 'yellow' | 'green';

export const Tones: Record<ToneName, { fill: string; badgeBackground: string; badgeText: string }> = {
  pink: { fill: Palette.pink500, badgeBackground: Palette.pink100, badgeText: Palette.red700 },
  blue: { fill: Palette.blue500, badgeBackground: Palette.blue100, badgeText: Palette.blue700 },
  yellow: { fill: Palette.yellow500, badgeBackground: Palette.yellow100, badgeText: Palette.brown700 },
  green: { fill: Palette.green200, badgeBackground: Palette.green200, badgeText: Palette.green700 },
};

export const BrandGradient = [Palette.yellow500, Palette.buttonYellow] as const;
export const BrandGradientDeep = [Palette.yellow700, Palette.brown500] as const;

export const Radius = {
  sm: 4,
  md: 12,
  card: 16,
  lg: 20,
  xl: 24,
  sheet: 28,
  full: 9999,
} as const;

export const Control = {
  height: 40,
  minWidth: 100,
  badgeHeight: 20,
  iconSize: 20,
  buttonIconSize: 16,
  searchHeight: 44,
  chipHeight: 36,
  disabledOpacity: 0.5,
} as const;

export type ThemeColor = keyof typeof Colors.light & keyof typeof Colors.dark;

export const Fonts = {
  heading: 'Fredoka_600SemiBold',
  headingMedium: 'Fredoka_500Medium',
  sans: 'Hind_400Regular',
  sansMedium: 'Hind_500Medium',
  sansSemiBold: 'Hind_600SemiBold',
  sansBold: 'Hind_700Bold',
  rounded: 'Fredoka_600SemiBold',
  mono: Platform.select({ ios: 'ui-monospace', default: 'monospace' }) ?? 'monospace',
} as const;

export const Spacing = {
  half: 2,
  one: 4,
  two: 8,
  three: 16,
  four: 24,
  five: 32,
  six: 64,
} as const;

export const BottomTabInset = Platform.select({ ios: 50, android: 80 }) ?? 0;
export const MaxContentWidth = 800;

export const TabBarHeight = 84;
