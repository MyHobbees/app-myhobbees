import { usePathname, useRouter, type Href } from 'expo-router';
import { User } from 'lucide-react-native';
import type { ReactNode } from 'react';
import { Pressable, StyleSheet, View, type PressableProps } from 'react-native';

import { NotificationsBell } from './notifications-bell';
import { ThemedText } from './themed-text';

import { Control, Palette, Radius, Spacing } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { useTheme } from '@/hooks/use-theme';
import { DESKTOP_MAX_WIDTH } from '@/lib/layout';

type PressState = { pressed: boolean; hovered?: boolean };
type NavProps = Omit<PressableProps, 'children'> & { isFocused?: boolean; children?: ReactNode };

export function DesktopNavLink({ children, isFocused, ...props }: NavProps) {
  const theme = useTheme();

  return (
    <Pressable
      {...props}
      accessibilityRole="link"
      accessibilityState={{ selected: Boolean(isFocused) }}
      style={({ pressed, hovered }: PressState) => [
        styles.link,
        isFocused && { backgroundColor: theme.brandSoft },
        pressed && styles.pressed,
        hovered && !isFocused && { backgroundColor: theme.surfaceYellow },
      ]}>
      <ThemedText type={isFocused ? 'smallBold' : 'small'} style={[styles.linkText, { color: theme.brandDeep }]}>
        {children}
      </ThemedText>
    </Pressable>
  );
}

export function DesktopProfileLink({ isFocused, ...props }: NavProps) {
  const theme = useTheme();

  return (
    <Pressable
      {...props}
      accessibilityRole="link"
      accessibilityLabel="Mon profil"
      accessibilityState={{ selected: Boolean(isFocused) }}
      style={({ pressed, hovered }: PressState) => [
        styles.profile,
        { backgroundColor: hovered || pressed ? theme.primaryHover : theme.primary },
        isFocused && { borderColor: Palette.ink },
      ]}>
      <User size={Control.iconSize} color={Palette.ink} />
    </Pressable>
  );
}

export function DesktopTopBarFrame({ links, profile }: { links: ReactNode; profile: ReactNode }) {
  const theme = useTheme();

  return (
    <View style={[styles.bar, { backgroundColor: theme.background, borderBottomColor: theme.border }]}>
      <View style={styles.inner}>
        <ThemedText type="h4" style={styles.brand}>
          MyHobbees
        </ThemedText>
        <View style={styles.links}>{links}</View>
        <NotificationsBell />
        {profile}
      </View>
    </View>
  );
}

const destinations: { label: string; href: Href; match: (path: string) => boolean }[] = [
  { label: 'Accueil', href: '/', match: (path) => path === '/' },
  { label: 'Tutos', href: '/tutos', match: (path) => path.startsWith('/tutos') || path.startsWith('/tutorial') || path.startsWith('/box') || path.startsWith('/telechargements') },
  { label: 'La ruche', href: '/communaute', match: (path) => path.startsWith('/communaute') || path.startsWith('/community') },
];

export function DesktopNav() {
  const desktop = useIsDesktop();
  const router = useRouter();
  const path = usePathname();

  if (!desktop) return null;

  return (
    <DesktopTopBarFrame
      links={destinations.map((entry) => (
        <DesktopNavLink key={entry.label} isFocused={entry.match(path)} onPress={() => router.navigate(entry.href)}>
          {entry.label}
        </DesktopNavLink>
      ))}
      profile={<DesktopProfileLink isFocused={path.startsWith('/profil')} onPress={() => router.navigate('/profil')} />}
    />
  );
}

const styles = StyleSheet.create({
  bar: {
    width: '100%',
    borderBottomWidth: 1,
    alignItems: 'center',
  },
  inner: {
    width: '100%',
    maxWidth: DESKTOP_MAX_WIDTH,
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.two,
    paddingVertical: Spacing.three,
    paddingHorizontal: 24,
  },
  brand: {
    fontSize: 26,
    lineHeight: 32,
    marginRight: Spacing.five - Spacing.two,
  },
  links: {
    flex: 1,
    flexDirection: 'row',
    gap: Spacing.two,
  },
  link: {
    paddingVertical: 4,
    paddingHorizontal: 10,
    borderRadius: Radius.sm,
  },
  linkText: {
    fontSize: 16,
    lineHeight: 24,
  },
  profile: {
    width: Control.height,
    height: Control.height,
    borderRadius: Radius.sm,
    borderWidth: 2,
    borderColor: 'transparent',
    alignItems: 'center',
    justifyContent: 'center',
  },
  pressed: {
    opacity: 0.7,
  },
});
