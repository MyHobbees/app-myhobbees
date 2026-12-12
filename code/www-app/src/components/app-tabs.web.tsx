import {
  Tabs,
  TabList,
  TabTrigger,
  TabSlot,
  TabTriggerSlotProps,
  TabListProps,
} from 'expo-router/ui';
import { useRouter } from 'expo-router';
import { Bell, User } from 'lucide-react-native';
import { Children, useEffect } from 'react';
import { Image, Pressable, StyleSheet, Text, useColorScheme, View } from 'react-native';

import { ThemedText } from './themed-text';
import { ThemedView } from './themed-view';

import { Colors, MaxContentWidth, Radius, Spacing } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { DESKTOP_MAX_WIDTH } from '@/lib/layout';
import { useNotificationsStore } from '@/stores/use-notifications-store';

export default function AppTabs() {
  const desktop = useIsDesktop();

  if (desktop) {
    return (
      <Tabs style={styles.desktopRoot}>
        <TabList asChild>
          <DesktopTopBar>
            <TabTrigger name="index" href="/" asChild>
              <DesktopTabButton>Accueil</DesktopTabButton>
            </TabTrigger>
            <TabTrigger name="tutos" href="/tutos" asChild>
              <DesktopTabButton>Tutos</DesktopTabButton>
            </TabTrigger>
            <TabTrigger name="communaute" href="/communaute" asChild>
              <DesktopTabButton>La ruche</DesktopTabButton>
            </TabTrigger>
            <TabTrigger name="profil" href="/profil" asChild>
              <DesktopProfileButton />
            </TabTrigger>
          </DesktopTopBar>
        </TabList>
        <TabSlot style={styles.desktopSlot} />
      </Tabs>
    );
  }

  return (
    <Tabs>
      <TabSlot style={{ height: '100%' }} />
      <TabList asChild>
        <CustomTabList>
          <TabTrigger name="index" href="/" asChild>
            <TabButton>Accueil</TabButton>
          </TabTrigger>
          <TabTrigger name="tutos" href="/tutos" asChild>
            <TabButton>Tutos</TabButton>
          </TabTrigger>
          <TabTrigger name="communaute" href="/communaute" asChild>
            <TabButton>Communauté</TabButton>
          </TabTrigger>
          <TabTrigger name="profil" href="/profil" asChild>
            <TabButton>Profil</TabButton>
          </TabTrigger>
        </CustomTabList>
      </TabList>
    </Tabs>
  );
}

export function TabButton({ children, isFocused, ...props }: TabTriggerSlotProps) {
  const scheme = useColorScheme();
  const colors = Colors[scheme === 'dark' ? 'dark' : 'light'];

  return (
    <Pressable {...props} style={({ pressed }) => pressed && styles.pressed}>
      <View
        style={[
          styles.tabButtonView,
          { backgroundColor: isFocused ? colors.brandSoft : colors.backgroundElement },
        ]}>
        <ThemedText type="small" style={{ color: isFocused ? colors.brand : colors.textSecondary }}>
          {children}
        </ThemedText>
      </View>
    </Pressable>
  );
}

export function CustomTabList(props: TabListProps) {
  const scheme = useColorScheme();
  const colors = Colors[scheme === 'dark' ? 'dark' : 'light'];

  return (
    <View {...props} style={styles.tabListContainer}>
      <ThemedView type="backgroundElement" style={styles.innerContainer}>
        <ThemedText type="smallBold" style={[styles.brandText, { color: colors.brand }]}>
          MyHobbees
        </ThemedText>
        {props.children}
      </ThemedView>
    </View>
  );
}

function DesktopTabButton({ children, isFocused, ...props }: TabTriggerSlotProps) {
  const scheme = useColorScheme();
  const colors = Colors[scheme === 'dark' ? 'dark' : 'light'];

  return (
    <Pressable
      {...props}
      accessibilityRole="link"
      style={({ pressed, hovered }: { pressed: boolean; hovered?: boolean }) => [
        styles.desktopTab,
        { backgroundColor: isFocused ? colors.brandSoft : hovered ? colors.backgroundSelected : 'transparent' },
        pressed && styles.pressed,
      ]}>
      <ThemedText type="smallBold" style={{ color: isFocused ? colors.brand : colors.text }}>
        {children}
      </ThemedText>
    </Pressable>
  );
}

function DesktopProfileButton({ isFocused, ...props }: TabTriggerSlotProps) {
  const scheme = useColorScheme();
  const colors = Colors[scheme === 'dark' ? 'dark' : 'light'];

  return (
    <Pressable
      {...props}
      accessibilityRole="link"
      accessibilityLabel="Profil"
      style={({ pressed }) => [
        styles.iconButton,
        { backgroundColor: isFocused ? colors.brandSoft : colors.backgroundSelected },
        pressed && styles.pressed,
      ]}>
      <User size={20} color={isFocused ? colors.brand : colors.text} />
    </Pressable>
  );
}

function BellButton() {
  const router = useRouter();
  const scheme = useColorScheme();
  const colors = Colors[scheme === 'dark' ? 'dark' : 'light'];
  const unread = useNotificationsStore((s) => s.unreadCount);
  const refreshUnread = useNotificationsStore((s) => s.refreshUnread);

  useEffect(() => {
    refreshUnread();
  }, [refreshUnread]);

  return (
    <Pressable
      accessibilityRole="link"
      accessibilityLabel="Notifications"
      onPress={() => router.push('/notifications')}
      style={({ pressed }) => [styles.iconButton, { backgroundColor: colors.backgroundSelected }, pressed && styles.pressed]}>
      <Bell size={20} color={colors.text} />
      {unread > 0 && (
        <View style={[styles.badge, { backgroundColor: colors.brand }]}>
          <Text style={styles.badgeText}>{unread > 9 ? '9+' : unread}</Text>
        </View>
      )}
    </Pressable>
  );
}

function DesktopTopBar(props: TabListProps) {
  const scheme = useColorScheme();
  const colors = Colors[scheme === 'dark' ? 'dark' : 'light'];
  const items = Children.toArray(props.children);
  const profile = items.pop();

  return (
    <View
      {...props}
      style={[styles.topBar, { backgroundColor: colors.backgroundElement, borderBottomColor: colors.hairline }]}>
      <View style={styles.topBarInner}>
        <Image source={require('../../assets/images/icon.png')} accessibilityLabel="MyHobbees" style={styles.logo} />
        <ThemedText type="smallBold" style={[styles.brandName, { color: colors.brand }]}>
          MyHobbees
        </ThemedText>
        <View style={styles.topBarLinks}>{items}</View>
        <BellButton />
        {profile}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  desktopRoot: {
    flex: 1,
  },
  desktopSlot: {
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
    paddingVertical: Spacing.two,
    paddingHorizontal: 20,
  },
  logo: {
    width: 36,
    height: 36,
    borderRadius: Radius.md,
  },
  brandName: {
    marginRight: Spacing.four,
  },
  topBarLinks: {
    flex: 1,
    flexDirection: 'row',
    gap: Spacing.one,
  },
  desktopTab: {
    paddingVertical: Spacing.two,
    paddingHorizontal: Spacing.three,
    borderRadius: Radius.full,
  },
  iconButton: {
    width: 40,
    height: 40,
    borderRadius: Radius.full,
    alignItems: 'center',
    justifyContent: 'center',
  },
  badge: {
    position: 'absolute',
    top: -2,
    right: -2,
    minWidth: 18,
    height: 18,
    borderRadius: Radius.full,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: 4,
  },
  badgeText: {
    color: '#ffffff',
    fontSize: 11,
    fontWeight: '700',
  },
  tabListContainer: {
    position: 'absolute',
    width: '100%',
    padding: Spacing.three,
    justifyContent: 'center',
    alignItems: 'center',
    flexDirection: 'row',
  },
  innerContainer: {
    paddingVertical: Spacing.two,
    paddingHorizontal: Spacing.five,
    borderRadius: Spacing.five,
    flexDirection: 'row',
    alignItems: 'center',
    flexGrow: 1,
    gap: Spacing.two,
    maxWidth: MaxContentWidth,
  },
  brandText: {
    marginRight: 'auto',
  },
  pressed: {
    opacity: 0.7,
  },
  tabButtonView: {
    paddingVertical: Spacing.one,
    paddingHorizontal: Spacing.three,
    borderRadius: Spacing.three,
  },
});
