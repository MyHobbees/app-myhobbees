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
import { Pressable, StyleSheet, View } from 'react-native';

import { DesktopNavLink, DesktopProfileLink, DesktopTopBarFrame } from './desktop-top-bar';
import { ThemedText } from './themed-text';

import { Control, Palette, Radius, Spacing, TabBarHeight } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { useTheme } from '@/hooks/use-theme';

export default function AppTabs() {
  const desktop = useIsDesktop();

  if (desktop) {
    return (
      <Tabs style={styles.root}>
        <TabList asChild>
          <DesktopTabsBar>
            <TabTrigger name="index" href="/" asChild>
              <DesktopNavLink>Accueil</DesktopNavLink>
            </TabTrigger>
            <TabTrigger name="tutos" href="/tutos" asChild>
              <DesktopNavLink>Tutos</DesktopNavLink>
            </TabTrigger>
            <TabTrigger name="communaute" href="/communaute" asChild>
              <DesktopNavLink>La ruche</DesktopNavLink>
            </TabTrigger>
            <TabTrigger name="profil" href="/profil" asChild>
              <DesktopProfileLink />
            </TabTrigger>
          </DesktopTabsBar>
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

function DesktopTabsBar(props: TabListProps) {
  const items = Children.toArray(props.children);
  const profile = items.pop();

  return <DesktopTopBarFrame links={items} profile={profile} />;
}

const styles = StyleSheet.create({
  root: {
    flex: 1,
  },
  slot: {
    flex: 1,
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
});
