import * as ImagePicker from 'expo-image-picker';
import { Stack, useRouter } from 'expo-router';
import { ImagePlus } from 'lucide-react-native';
import { useEffect, useState } from 'react';
import { ScrollView, StyleSheet, View } from 'react-native';

import { CText } from '@/components/community/c-text';
import { FormField } from '@/components/community/form-field';
import { InitialsAvatar } from '@/components/community/initials-avatar';
import { PillButton } from '@/components/community/pill-button';
import { TopBar } from '@/components/community/top-bar';
import { CommunityButtonSize, CommunityColors, CommunityRadius } from '@/constants/community-style';
import { ApiError, profileApi, uploadAvatar, type AppProfile } from '@/lib/api';
import { isValidUsername, USERNAME_ERROR, validateAvatarAsset } from '@/lib/avatar';
import { useAuthStore } from '@/stores/use-auth-store';
import { useProfileStore } from '@/stores/use-profile-store';

type PickedAvatar = { uri: string; contentType: string };

export default function EditProfileScreen() {
  const router = useRouter();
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
    <View style={styles.page}>
      <Stack.Screen options={{ headerShown: false }} />
      <TopBar title="Mes informations" titleSize="h4" close />
      <ScrollView contentContainerStyle={styles.scroll} keyboardShouldPersistTaps="handled">
        <View style={styles.inner}>
          <View style={styles.avatarBlock}>
            <InitialsAvatar name={name} uri={picked?.uri ?? avatarUri} size={96} color={CommunityColors.yellow500} />
            <PillButton label="Choisir une photo" variant="secondary" icon={ImagePlus} onPress={pickAvatar} />
          </View>

          <View style={styles.card}>
            <FormField label="Nom affiché" value={displayName} onChangeText={setDisplayName} maxLength={60} />
            <FormField
              label="Pseudo dans la ruche"
              value={username}
              onChangeText={setUsername}
              autoCapitalize="none"
              autoCorrect={false}
              maxLength={30}
            />
            <FormField label="E-mail" value={email} editable={false} />
          </View>

          {error ? (
            <CText variant="small" color={CommunityColors.red700}>
              {error}
            </CText>
          ) : null}

          <PillButton
            label={saving ? 'Enregistrement…' : 'Enregistrer'}
            onPress={save}
            disabled={saving}
            style={[CommunityButtonSize.large, styles.save]}
          />
        </View>
      </ScrollView>
    </View>
  );
}

const styles = StyleSheet.create({
  page: {
    flex: 1,
    backgroundColor: CommunityColors.cream,
  },
  scroll: {
    paddingHorizontal: 20,
    paddingBottom: 32,
    alignItems: 'center',
  },
  inner: {
    width: '100%',
    maxWidth: 560,
    gap: 16,
  },
  avatarBlock: {
    alignItems: 'center',
    gap: 12,
  },
  card: {
    backgroundColor: CommunityColors.white,
    borderRadius: CommunityRadius.card,
    padding: 16,
    gap: 14,
  },
  save: {
    alignSelf: 'stretch',
  },
});
