import {
  Tabs,
  TabList,
  TabTrigger,
  TabSlot,
  TabTriggerSlotProps,
  TabListProps,
} from 'expo-router/ui';
import { House, MessagesSquare, SquarePlay, User, type LucideIcon } from 'lucide-react-native';
import { Children } from 'react';
import { Image, Pressable, StyleSheet, View } from 'react-native';

import { NotificationsBell } from './notifications-bell';
import { ThemedText } from './themed-text';

import { Control, Palette, Radius, Spacing, TabBarHeight } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { useTheme } from '@/hooks/use-theme';
import { DESKTOP_MAX_WIDTH } from '@/lib/layout';

type PressState = { pressed: boolean; hovered?: boolean };

export default function AppTabs() {
  const desktop = useIsDesktop();

  if (desktop) {
    return (
      <Tabs style={styles.root}>
        <TabList asChild>
          <DesktopTopBar>
            <TabTrigger name="index" href="/" asChild>
              <DesktopTabLink>Accueil</DesktopTabLink>
            </TabTrigger>
            <TabTrigger name="tutos" href="/tutos" asChild>
              <DesktopTabLink>Tutos</DesktopTabLink>
            </TabTrigger>
            <TabTrigger name="communaute" href="/communaute" asChild>
              <DesktopTabLink>La ruche</DesktopTabLink>
            </TabTrigger>
            <TabTrigger name="profil" href="/profil" asChild>
              <DesktopProfileButton />
            </TabTrigger>
          </DesktopTopBar>
        </TabList>
        <TabSlot style={styles.slot} />
      </Tabs>
    );
  }

  return (
    <Tabs style={styles.root}>
      <TabSlot style={styles.slot} />
      <TabList asChild>
        <MobileTabBar>
          <TabTrigger name="index" href="/" asChild>
            <MobileTabButton icon={House}>Accueil</MobileTabButton>
          </TabTrigger>
          <TabTrigger name="tutos" href="/tutos" asChild>
            <MobileTabButton icon={SquarePlay}>Tutos</MobileTabButton>
          </TabTrigger>
          <TabTrigger name="communaute" href="/communaute" asChild>
            <MobileTabButton icon={MessagesSquare}>La ruche</MobileTabButton>
          </TabTrigger>
          <TabTrigger name="profil" href="/profil" asChild>
            <MobileTabButton icon={User}>Profil</MobileTabButton>
          </TabTrigger>
        </MobileTabBar>
      </TabList>
    </Tabs>
  );
}

type MobileTabButtonProps = TabTriggerSlotProps & { icon: LucideIcon };

export function MobileTabButton({ children, isFocused, icon: Icon, ...props }: MobileTabButtonProps) {
  const theme = useTheme();

  return (
    <Pressable {...props} accessibilityRole="link" accessibilityState={{ selected: Boolean(isFocused) }} style={styles.mobileTab}>
      <View style={[styles.mobileTabPill, isFocused && { backgroundColor: theme.primary }]}>
        <Icon size={Control.iconSize} color={isFocused ? Palette.ink : theme.text} />
      </View>
      <ThemedText type={isFocused ? 'captionBold' : 'caption'}>{children}</ThemedText>
    </Pressable>
  );
}

export function MobileTabBar(props: TabListProps) {
  const theme = useTheme();

  return (
    <View
      {...props}
      style={[styles.mobileBar, { backgroundColor: theme.backgroundElement, borderTopColor: theme.hairline }]}>
      {props.children}
    </View>
  );
}

function DesktopTabLink({ children, isFocused, ...props }: TabTriggerSlotProps) {
  const theme = useTheme();

  return (
    <Pressable
      {...props}
      accessibilityRole="link"
      accessibilityState={{ selected: Boolean(isFocused) }}
      style={({ pressed, hovered }: PressState) => [
        styles.desktopLink,
        isFocused && { backgroundColor: theme.brandSoft },
        pressed && styles.pressed,
        hovered && !isFocused && { backgroundColor: theme.surfaceYellow },
      ]}>
      <ThemedText
        type={isFocused ? 'smallBold' : 'small'}
        style={[styles.desktopLinkText, { color: theme.brandDeep }]}>
        {children}
      </ThemedText>
    </Pressable>
  );
}

function DesktopProfileButton({ isFocused, ...props }: TabTriggerSlotProps) {
  const theme = useTheme();

  return (
    <Pressable
      {...props}
      accessibilityRole="link"
      accessibilityLabel="Mon profil"
      accessibilityState={{ selected: Boolean(isFocused) }}
      style={({ pressed, hovered }: PressState) => [
        styles.profileButton,
        { backgroundColor: hovered || pressed ? theme.primaryHover : theme.primary },
        isFocused && { borderColor: Palette.ink },
      ]}>
      <User size={Control.iconSize} color={Palette.ink} />
    </Pressable>
  );
}

function DesktopTopBar(props: TabListProps) {
  const theme = useTheme();
  const items = Children.toArray(props.children);
  const profile = items.pop();

  return (
    <View
      {...props}
      style={[styles.topBar, { backgroundColor: theme.background, borderBottomColor: theme.border }]}>
      <View style={styles.topBarInner}>
        <View style={styles.brand}>
          <Image source={require('../../assets/images/icon.png')} accessibilityLabel="" style={styles.logo} />
          <ThemedText type="h4" style={styles.brandName}>
            MyHobbees
          </ThemedText>
        </View>
        <View style={styles.topBarLinks}>{items}</View>
        <NotificationsBell />
        {profile}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  root: {
    flex: 1,
  },
  slot: {
    flex: 1,
  },
  topBar: {
    width: '100%',
    borderBottomWidth: 1,
    alignItems: 'center',
  },
  topBarInner: {
    width: '100%',
    maxWidth: DESKTOP_MAX_WIDTH,
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.two,
    paddingVertical: Spacing.three,
    paddingHorizontal: 24,
  },
  brand: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.two,
    marginRight: Spacing.five - Spacing.two,
  },
  logo: {
    width: 32,
    height: 32,
    borderRadius: Radius.md,
  },
  brandName: {
    fontSize: 26,
    lineHeight: 32,
  },
  topBarLinks: {
    flex: 1,
    flexDirection: 'row',
    gap: Spacing.two,
  },
  desktopLink: {
    paddingVertical: 4,
    paddingHorizontal: 10,
    borderRadius: Radius.sm,
  },
  desktopLinkText: {
    fontSize: 16,
    lineHeight: 24,
  },
  profileButton: {
    width: Control.height,
    height: Control.height,
    borderRadius: Radius.sm,
    borderWidth: 2,
    borderColor: 'transparent',
    alignItems: 'center',
    justifyContent: 'center',
  },
  mobileBar: {
    height: TabBarHeight,
    paddingTop: Spacing.two,
    paddingHorizontal: 12,
    paddingBottom: 20,
    borderTopWidth: 1,
    flexDirection: 'row',
    gap: Spacing.one,
  },
  mobileTab: {
    flex: 1,
    alignItems: 'center',
    gap: Spacing.one,
  },
  mobileTabPill: {
    width: 56,
    height: 32,
    borderRadius: Radius.full,
    alignItems: 'center',
    justifyContent: 'center',
  },
  pressed: {
    opacity: 0.7,
  },
});
