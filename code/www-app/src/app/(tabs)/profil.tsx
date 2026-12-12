import { useRouter } from 'expo-router';
import { ChevronRight, Lock, Pencil } from 'lucide-react-native';
import { useEffect, type ReactNode } from 'react';
import { Platform, Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { ThemedText } from '@/components/themed-text';
import { IconButton } from '@/components/ui/icon-button';
import { Avatar } from '@/components/ui/avatar';
import { AppButton } from '@/components/ui/app-button';
import { ToggleSwitch } from '@/components/ui/toggle-switch';
import { DifficultySelector } from '@/components/difficulty-selector';
import { MyBoxesList } from '@/components/my-boxes-list';
import { PushPreference } from '@/components/push-opt-in';
import { BadgeIcon } from '@/components/ui/badge-medal';
import { BottomTabInset, Fonts, Palette, Radius, Tones } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { useTheme } from '@/hooks/use-theme';
import { profileApi } from '@/lib/api';
import { accentKeyFor } from '@/lib/community';
import { DESKTOP_MAX_WIDTH } from '@/lib/layout';
import { type PreferenceKey } from '@/lib/notifications-api';
import { useAuthStore } from '@/stores/use-auth-store';
import { useCatalogue } from '@/stores/use-catalogue-store';
import { useNotificationsStore } from '@/stores/use-notifications-store';
import { useProfileStore } from '@/stores/use-profile-store';
import { completedTutorialsCount, useProgressionStore } from '@/stores/use-progression-store';

const notificationToggles: { key: PreferenceKey; label: string; hint: string }[] = [
  { key: 'shipment', label: 'Expédition de ma box', hint: 'Quand ta prochaine box part de la ruche' },
  { key: 'community', label: 'Activité dans la ruche', hint: 'Likes, réponses et commentaires' },
  { key: 'reminders', label: 'Rappels de progression', hint: 'Un petit coup de pouce pour garder ta série' },
];

function Card({ title, desktop, children }: { title?: string; desktop: boolean; children: ReactNode }) {
  const theme = useTheme();
  return (
    <View style={[styles.card, desktop && styles.cardDesktop, { backgroundColor: theme.backgroundElement }]}>
      {title ? <ThemedText type={desktop ? 'h4' : 'h5'}>{title}</ThemedText> : null}
      {children}
    </View>
  );
}

export default function ProfileScreen() {
  const router = useRouter();
  const desktop = useIsDesktop();
  const theme = useTheme();
  const insets = useSafeAreaInsets();
  const authUser = useAuthStore((s) => s.user);
  const avatarUri = useProfileStore((s) => s.avatarUri);
  const setAvatarUri = useProfileStore((s) => s.setAvatarUri);
  const progress = useProgressionStore((s) => s.progress);
  const refresh = useProgressionStore((s) => s.refresh);
  const stepsDone = useProgressionStore((s) => s.stepsDone);
  useCatalogue();

  const preferences = useNotificationsStore((s) => s.preferences);
  const loadPreferences = useNotificationsStore((s) => s.loadPreferences);
  const setPreference = useNotificationsStore((s) => s.setPreference);

  useEffect(() => {
    refresh();
  }, [refresh]);

  useEffect(() => {
    loadPreferences();
  }, [loadPreferences]);

  useEffect(() => {
    profileApi
      .get()
      .then((p) => setAvatarUri(p.avatarUrl || null))
      .catch(() => {});
  }, [setAvatarUri]);

  const name = authUser?.displayName ?? '';
  const handle = authUser?.username ? `@${authUser.username} · Niveau ${progress?.level ?? 1}` : `Niveau ${progress?.level ?? 1}`;
  const badges = progress?.badges ?? [];
  const unlocked = badges.filter((badge) => badge.unlocked).length;
  const edit = () => router.push('/profile/edit');

  const stats = [
    { value: String(completedTutorialsCount(stepsDone)), label: desktop ? 'tutos' : 'tutos terminés' },
    { value: String(progress?.points ?? 0), label: 'points XP' },
    { value: `${progress?.streak ?? 0} j`, label: 'de série' },
  ];

  const avatar = (size: number) => (
    <View>
      <Avatar name={name} uri={avatarUri} size={size} color={Palette.yellow500} />
      <IconButton
        icon={Pencil}
        tone="blue"
        label="Modifier mon avatar"
        onPress={edit}
        style={[styles.avatarEdit, desktop && styles.avatarEditDesktop, { borderColor: theme.background }]}
      />
    </View>
  );

  const identity = (
    <View style={[styles.identity, desktop && styles.identityDesktop, desktop && { backgroundColor: theme.background }]}>
      {avatar(desktop ? 120 : 96)}
      <View style={styles.centerText}>
        <ThemedText type={desktop ? 'h4' : 'h4'} style={styles.centered}>
          {name}
        </ThemedText>
        <ThemedText type="small" style={styles.centered}>
          {handle}
        </ThemedText>
      </View>
      <View style={styles.stats}>
        {stats.map((stat) => (
          <View key={stat.label} style={[styles.stat, { backgroundColor: theme.backgroundElement }]}>
            <ThemedText type={desktop ? 'h4' : 'h5'} style={[styles.centered, styles.statValue]}>
              {stat.value}
            </ThemedText>
            <ThemedText type="caption" style={styles.centered}>
              {stat.label}
            </ThemedText>
          </View>
        ))}
      </View>
    </View>
  );

  const badgesBlock = (
    <>
      <ThemedText type="h5">
        Mes badges{badges.length > 0 ? ` · ${unlocked} sur ${badges.length}` : ''}
      </ThemedText>
      {badges.length === 0 ? (
        <ThemedText type="small">Tes badges apparaîtront ici au fil de tes créations.</ThemedText>
      ) : (
        <View style={styles.badgeGrid}>
          {badges.map((badge) => (
            <View key={badge.id} style={styles.badgeCell}>
              {badge.unlocked ? (
                <View style={[styles.badgeCircle, { backgroundColor: Tones[accentKeyFor(badge.id)].fill }]}>
                  <BadgeIcon badgeId={badge.id} size={24} color={Palette.ink} />
                </View>
              ) : (
                <View style={[styles.badgeCircle, styles.badgeLocked, { backgroundColor: theme.backgroundElement }]}>
                  <Lock size={20} color={theme.text} />
                </View>
              )}
              <ThemedText type="caption" style={styles.centered} numberOfLines={2}>
                {badge.title}
              </ThemedText>
            </View>
          ))}
        </View>
      )}
    </>
  );

  const infoRows = [
    { label: 'Nom affiché', value: name },
    { label: 'Pseudo dans la ruche', value: authUser?.username ?? '' },
    { label: 'E-mail', value: authUser?.email ?? '' },
  ];

  const info = desktop ? (
    <Card title="Mes informations" desktop>
      <View style={styles.infoGrid}>
        {infoRows.map((row) => (
          <View key={row.label} style={styles.infoCell}>
            <ThemedText type="caption">{row.label}</ThemedText>
            <ThemedText type="defaultBold">{row.value || '—'}</ThemedText>
          </View>
        ))}
      </View>
      <View style={styles.actionEnd}>
        <AppButton label="Modifier mes informations" onPress={edit} />
      </View>
    </Card>
  ) : (
    <View style={[styles.card, { backgroundColor: theme.backgroundElement }]}>
      <ThemedText type="h5" style={styles.infoTitle}>
        Mes informations
      </ThemedText>
      {infoRows.map((row, index) => (
        <Pressable
          key={row.label}
          accessibilityRole={row.label === 'E-mail' ? undefined : 'button'}
          disabled={row.label === 'E-mail'}
          onPress={edit}
          style={[styles.infoRow, index < infoRows.length - 1 && { borderBottomWidth: 1, borderBottomColor: theme.hairline }]}>
          <View style={styles.grow}>
            <ThemedText type="caption">{row.label}</ThemedText>
            <ThemedText type="smallBold">{row.value || '—'}</ThemedText>
          </View>
          {row.label === 'E-mail' ? null : <ChevronRight size={20} color={theme.text} />}
        </Pressable>
      ))}
    </View>
  );

  const notifications = (
    <Card title={desktop ? 'Notifications' : 'Notifications push'} desktop={desktop}>
      <View>
        {notificationToggles.map(({ key, label, hint }) => (
          <View key={key} style={styles.toggleRow}>
            <View style={styles.grow}>
              <ThemedText type={desktop ? 'defaultBold' : 'smallBold'}>{label}</ThemedText>
              <ThemedText type={desktop ? 'small' : 'caption'}>{hint}</ThemedText>
            </View>
            <ToggleSwitch
              label={label}
              value={preferences?.[key] ?? true}
              disabled={!preferences}
              onValueChange={(value) => setPreference(key, value)}
            />
          </View>
        ))}
        <PushPreference />
      </View>
      <ThemedText type="caption">Les avis de modération sont toujours envoyés.</ThemedText>
    </Card>
  );

  const difficulty = (
    <Card title="Difficulté de ma prochaine box" desktop={desktop}>
      <ThemedText type={desktop ? 'default' : 'small'}>
        Tes box suivent ton parcours automatiquement. Tu peux choisir un autre niveau pour ta prochaine expédition.
      </ThemedText>
      <DifficultySelector />
    </Card>
  );

  const boxes = (
    <Card title="Mes box" desktop={desktop}>
      <MyBoxesList />
    </Card>
  );

  if (desktop) {
    return (
      <ScrollView style={{ backgroundColor: theme.surfacePink }} contentContainerStyle={styles.desktopContent}>
        <View style={styles.desktopInner}>
          <View style={styles.aside}>
            {identity}
            <Card desktop>{badgesBlock}</Card>
          </View>
          <View style={styles.main}>
            {difficulty}
            {info}
            {boxes}
            {notifications}
          </View>
        </View>
      </ScrollView>
    );
  }

  const bottom = Platform.OS === 'ios' ? 32 : BottomTabInset + insets.bottom + 32;

  return (
    <ScrollView style={[styles.mobilePage, { backgroundColor: theme.surfacePink }]} contentContainerStyle={{ paddingBottom: bottom }}>
      <View
        style={[
          styles.mobileHeader,
          { backgroundColor: theme.background, paddingTop: Platform.OS === 'web' ? 32 : insets.top + 16 },
        ]}>{identity}</View>
      <View style={styles.mobileBody}>
        {difficulty}
        <View style={styles.badgesMobile}>{badgesBlock}</View>
        {info}
        {boxes}
        {notifications}
      </View>
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  grow: {
    flex: 1,
  },
  centered: {
    textAlign: 'center',
  },
  centerText: {
    alignItems: 'center',
    gap: 2,
  },
  mobilePage: {
    flex: 1,
  },
  mobileHeader: {
    paddingHorizontal: 20,
    paddingBottom: 20,
  },
  mobileBody: {
    paddingHorizontal: 20,
    paddingTop: 16,
    gap: 16,
  },
  badgesMobile: {
    gap: 10,
  },
  identity: {
    alignItems: 'center',
    gap: 10,
  },
  identityDesktop: {
    borderRadius: Radius.xl,
    paddingVertical: 28,
    paddingHorizontal: 20,
    gap: 12,
  },
  avatarEdit: {
    position: 'absolute',
    right: -4,
    bottom: -4,
    borderRadius: Radius.full,
    borderWidth: 3,
  },
  avatarEditDesktop: {
    right: 0,
    bottom: 0,
  },
  stats: {
    flexDirection: 'row',
    gap: 8,
    alignSelf: 'stretch',
    marginTop: 6,
  },
  stat: {
    flex: 1,
    borderRadius: Radius.card,
    paddingVertical: 10,
    paddingHorizontal: 4,
  },
  statValue: {
    fontFamily: Fonts.heading,
  },
  card: {
    borderRadius: 20,
    padding: 16,
    gap: 12,
  },
  cardDesktop: {
    borderRadius: Radius.xl,
    padding: 24,
    gap: 14,
  },
  badgeGrid: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    rowGap: 12,
  },
  badgeCell: {
    width: '25%',
    alignItems: 'center',
    gap: 4,
    paddingHorizontal: 4,
  },
  badgeCircle: {
    width: 52,
    height: 52,
    borderRadius: Radius.full,
    alignItems: 'center',
    justifyContent: 'center',
  },
  badgeLocked: {
    borderWidth: 2,
    borderStyle: 'dashed',
    borderColor: Palette.brown300,
  },
  infoTitle: {
    marginTop: 4,
  },
  infoRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    paddingVertical: 12,
  },
  infoGrid: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 14,
  },
  infoCell: {
    flexGrow: 1,
    flexBasis: 240,
    gap: 2,
  },
  actionEnd: {
    flexDirection: 'row',
    justifyContent: 'flex-end',
  },
  toggleRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    paddingVertical: 10,
  },
  desktopContent: {
    alignItems: 'center',
  },
  desktopInner: {
    width: '100%',
    maxWidth: DESKTOP_MAX_WIDTH,
    paddingHorizontal: 24,
    paddingTop: 40,
    paddingBottom: 64,
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: 24,
  },
  aside: {
    flexBasis: 320,
    flexShrink: 0,
    gap: 16,
  },
  main: {
    flex: 1,
    minWidth: 0,
    gap: 16,
  },
});
