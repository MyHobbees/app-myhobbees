import { useRouter } from 'expo-router';
import { Flame } from 'lucide-react-native';
import { useEffect } from 'react';
import { StyleSheet, Switch, View } from 'react-native';

import { DifficultySelector } from '@/components/difficulty-selector';
import { MyBoxesList } from '@/components/my-boxes-list';
import { PushPreference } from '@/components/push-opt-in';
import { ScreenHeader } from '@/components/screen-header';
import { ResponsiveColumns, SideColumn } from '@/components/responsive-columns';
import { Screen } from '@/components/screen';
import { ThemedText } from '@/components/themed-text';
import { AppButton } from '@/components/ui/app-button';
import { Avatar } from '@/components/ui/avatar';
import { BadgeMedal } from '@/components/ui/badge-medal';
import { SectionHeader } from '@/components/ui/section-header';
import { Fonts, Radius, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { profileApi } from '@/lib/api';
import { initialsOf, paletteColorFor } from '@/lib/avatar';
import { type PreferenceKey } from '@/lib/notifications-api';
import { presetAvatars } from '@/lib/mock/user';
import { useAuthStore } from '@/stores/use-auth-store';
import { useCatalogue } from '@/stores/use-catalogue-store';
import { useNotificationsStore } from '@/stores/use-notifications-store';
import { useProfileStore } from '@/stores/use-profile-store';
import { completedTutorialsCount, useProgressionStore } from '@/stores/use-progression-store';

const notificationToggles: { key: PreferenceKey; label: string }[] = [
  { key: 'shipment', label: 'Expédition' },
  { key: 'community', label: 'Communauté' },
  { key: 'reminders', label: 'Rappels' },
];

export default function ProfileScreen() {
  const router = useRouter();
  const theme = useTheme();
  const profile = useProfileStore();
  const authUser = useAuthStore((s) => s.user);
  const setAvatarUri = useProfileStore((s) => s.setAvatarUri);
  const progress = useProgressionStore((s) => s.progress);
  const refresh = useProgressionStore((s) => s.refresh);
  useCatalogue();
  const stepsDone = useProgressionStore((s) => s.stepsDone);

  useEffect(() => {
    refresh();
  }, [refresh]);

  const preferences = useNotificationsStore((s) => s.preferences);
  const loadPreferences = useNotificationsStore((s) => s.loadPreferences);
  const setPreference = useNotificationsStore((s) => s.setPreference);

  useEffect(() => {
    loadPreferences();
  }, [loadPreferences]);

  const xp = progress?.points ?? 0;
  const streakDays = progress?.streak ?? 0;

  useEffect(() => {
    profileApi
      .get()
      .then((p) => setAvatarUri(p.avatarUrl || null))
      .catch(() => {});
  }, [setAvatarUri]);

  const preset = presetAvatars.find((p) => p.id === profile.presetAvatarId);
  const stats = [
    { label: 'XP', value: String(xp) },
    { label: 'Série', value: `${streakDays} j`, icon: Flame },
    { label: 'Tutos terminés', value: String(completedTutorialsCount(stepsDone)) },
  ];

  return (
    <Screen>
      <ScreenHeader title="Profil" />

      <ResponsiveColumns sideFirst sideWidth={320}>
      <SideColumn>
      <View style={styles.identity}>
        <Avatar
          uri={profile.avatarUri}
          initials={authUser?.displayName ? initialsOf(authUser.displayName) : undefined}
          emoji={preset?.emoji}
          backgroundColor={authUser?.displayName ? paletteColorFor(authUser.username) : preset?.background}
          size={84}
        />
        <ThemedText type="subtitle" style={styles.name}>
          {authUser?.displayName ?? `${profile.firstName} ${profile.lastName}`}
        </ThemedText>
        <View style={[styles.levelChip, { backgroundColor: theme.brandSoft }]}>
          <ThemedText type="smallBold" style={{ color: theme.brand }}>
            Niveau {progress?.level ?? 1}
          </ThemedText>
        </View>
        <ThemedText type="small" themeColor="textSecondary" style={styles.bio}>
          {profile.bio}
        </ThemedText>
      </View>

      <View style={styles.statsRow}>
        {stats.map((stat) => (
          <View key={stat.label} style={[styles.stat, { backgroundColor: theme.backgroundElement }]}>
            <View style={styles.statValueRow}>
              <ThemedText type="smallBold" style={styles.statValue}>
                {stat.value}
              </ThemedText>
              {stat.icon && <stat.icon size={16} color={theme.brand} />}
            </View>
            <ThemedText type="small" themeColor="textSecondary">
              {stat.label}
            </ThemedText>
          </View>
        ))}
      </View>
      </SideColumn>

      <View>
        <SectionHeader title="Mes badges" />
        <View style={styles.badgeGrid}>
          {(progress?.badges ?? []).map((badge) => (
            <View key={badge.id} style={styles.badgeCell}>
              <BadgeMedal
                badgeId={badge.id}
                title={badge.title}
                description={badge.description}
                unlocked={badge.unlocked}
              />
            </View>
          ))}
        </View>
      </View>

      <View>
        <SectionHeader title="Difficulté de ma prochaine box" />
        <DifficultySelector />
      </View>

      <View>
        <SectionHeader title="Mes box" />
        <MyBoxesList />
      </View>

      <View>
        <SectionHeader title="Notifications" />
        <View style={[styles.prefs, { backgroundColor: theme.backgroundElement }]}>
          {notificationToggles.map(({ key, label }) => (
            <View key={key} style={styles.prefRow}>
              <ThemedText type="small">{label}</ThemedText>
              <Switch
                value={preferences?.[key] ?? true}
                disabled={!preferences}
                onValueChange={(value) => setPreference(key, value)}
                trackColor={{ true: theme.brand }}
              />
            </View>
          ))}
        </View>
        <ThemedText type="small" themeColor="textSecondary" style={styles.prefsHelp}>
          Les avis de modération sont toujours envoyés.
        </ThemedText>
        <PushPreference />
      </View>

      <AppButton label="Modifier mes informations" variant="secondary" onPress={() => router.push('/profile/edit')} />
      </ResponsiveColumns>
    </Screen>
  );
}

const styles = StyleSheet.create({
  identity: {
    alignItems: 'center',
    gap: Spacing.two,
  },
  name: {
    fontSize: 24,
    lineHeight: 32,
  },
  levelChip: {
    paddingVertical: 4,
    paddingHorizontal: Spacing.three,
    borderRadius: Radius.full,
  },
  bio: {
    textAlign: 'center',
  },
  statsRow: {
    flexDirection: 'row',
    gap: Spacing.two,
  },
  stat: {
    flex: 1,
    alignItems: 'center',
    borderRadius: Radius.lg,
    paddingVertical: Spacing.three,
    gap: 2,
  },
  statValueRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.one,
  },
  statValue: {
    fontSize: 17,
    fontFamily: Fonts.rounded,
  },
  prefs: {
    borderRadius: Radius.lg,
    paddingHorizontal: Spacing.three,
    paddingVertical: Spacing.one,
  },
  prefRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingVertical: Spacing.two,
  },
  prefsHelp: {
    marginTop: Spacing.two,
  },
  badgeGrid: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: Spacing.two,
  },
  badgeCell: {
    flexBasis: '31%',
    flexGrow: 1,
  },
});
