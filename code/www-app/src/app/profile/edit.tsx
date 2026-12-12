import * as ImagePicker from 'expo-image-picker';
import { useRouter } from 'expo-router';
import { useEffect, useState } from 'react';
import { ScrollView, StyleSheet, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { AppButton } from '@/components/ui/app-button';
import { AppInput } from '@/components/ui/app-input';
import { Avatar } from '@/components/ui/avatar';
import { MaxContentWidth, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { ApiError, profileApi, uploadAvatar, type AppProfile } from '@/lib/api';
import { initialsOf, isValidUsername, paletteColorFor, USERNAME_ERROR, validateAvatarAsset } from '@/lib/avatar';
import { useAuthStore } from '@/stores/use-auth-store';
import { useProfileStore } from '@/stores/use-profile-store';

type PickedAvatar = { uri: string; contentType: string };

export default function EditProfileScreen() {
  const router = useRouter();
  const theme = useTheme();
  const avatarUri = useProfileStore((s) => s.avatarUri);
  const setAvatarUri = useProfileStore((s) => s.setAvatarUri);
  const authUser = useAuthStore((s) => s.user);

  const [email, setEmail] = useState(authUser?.email ?? '');
  const [displayName, setDisplayName] = useState(authUser?.displayName ?? '');
  const [username, setUsername] = useState(authUser?.username ?? '');
  const [picked, setPicked] = useState<PickedAvatar | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    profileApi
      .get()
      .then((p) => {
        setEmail(p.email);
        setDisplayName((current) => current || p.displayName);
        setUsername((current) => current || p.username);
        setAvatarUri(p.avatarUrl || null);
      })
      .catch(() => {});
  }, [setAvatarUri]);

  async function pickAvatar() {
    const result = await ImagePicker.launchImageLibraryAsync({
      mediaTypes: ['images'],
      allowsEditing: true,
      aspect: [1, 1],
      quality: 0.7,
    });
    if (result.canceled) return;
    const asset = result.assets[0];
    const problem = validateAvatarAsset(asset);
    if (problem) {
      setError(problem);
      return;
    }
    setError(null);
    setPicked({ uri: asset.uri, contentType: asset.mimeType as string });
  }

  function applyProfile(profile: AppProfile) {
    const { token, user, login } = useAuthStore.getState();
    if (token && user) {
      login(token, {
        ...user,
        displayName: profile.displayName,
        username: profile.username,
        avatarKey: profile.avatarKey,
      });
    }
    setAvatarUri(profile.avatarUrl || null);
  }

  async function save() {
    if (!isValidUsername(username.trim())) {
      setError(USERNAME_ERROR);
      return;
    }
    setError(null);
    setSaving(true);
    try {
      if (picked) {
        applyProfile(await uploadAvatar(picked.uri, picked.contentType));
        setPicked(null);
      }
      applyProfile(await profileApi.update(displayName.trim(), username.trim()));
      router.back();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : 'Une erreur est survenue');
    } finally {
      setSaving(false);
    }
  }

  const name = displayName || authUser?.displayName || username;

  return (
    <ScrollView style={{ backgroundColor: theme.background }} contentContainerStyle={styles.scroll}>
      <View style={styles.inner}>
        <View style={styles.avatarBlock}>
          <Avatar
            uri={picked?.uri ?? avatarUri}
            initials={initialsOf(name)}
            backgroundColor={paletteColorFor(username)}
            size={92}
          />
          <AppButton label="📷 Choisir une photo" variant="secondary" small onPress={pickAvatar} />
        </View>

        <View style={styles.field}>
          <ThemedText type="small" themeColor="textSecondary">
            Nom affiché
          </ThemedText>
          <AppInput value={displayName} onChangeText={setDisplayName} maxLength={60} />
        </View>
        <View style={styles.field}>
          <ThemedText type="small" themeColor="textSecondary">
            Nom d&apos;utilisateur (ruche)
          </ThemedText>
          <AppInput value={username} onChangeText={setUsername} autoCapitalize="none" autoCorrect={false} maxLength={30} />
        </View>
        <View style={styles.field}>
          <ThemedText type="small" themeColor="textSecondary">
            Email
          </ThemedText>
          <AppInput value={email} editable={false} />
        </View>

        {error ? (
          <ThemedText type="small" style={{ color: theme.brand }}>
            {error}
          </ThemedText>
        ) : null}

        <AppButton label={saving ? 'Enregistrement…' : 'Enregistrer'} onPress={save} disabled={saving} />
      </View>
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  scroll: {
    padding: Spacing.three,
    alignItems: 'center',
  },
  inner: {
    width: '100%',
    maxWidth: MaxContentWidth,
    gap: Spacing.three,
  },
  avatarBlock: {
    alignItems: 'center',
    gap: Spacing.three,
  },
  field: {
    gap: Spacing.one,
  },
});
