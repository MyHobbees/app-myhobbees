import { useLocalSearchParams, useRouter } from 'expo-router';
import { useState } from 'react';

import { AuthScreen } from '@/components/auth-screen';
import { ThemedText } from '@/components/themed-text';
import { AppButton } from '@/components/ui/app-button';
import { AppInput } from '@/components/ui/app-input';
import { ApiError, authApi } from '@/lib/api';
import { safeNextPath } from '@/lib/redirect';
import { useAuthStore } from '@/stores/use-auth-store';

export default function LoginScreen() {
  const router = useRouter();
  const { next, activated, reset } = useLocalSearchParams<{
    next?: string;
    activated?: string;
    reset?: string;
  }>();
  const login = useAuthStore((s) => s.login);
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const notice = activated
    ? 'Compte activé, connecte-toi pour commencer.'
    : reset
      ? 'Mot de passe modifié, connecte-toi.'
      : null;

  const submit = async () => {
    if (loading) return;
    setLoading(true);
    setError(null);
    try {
      const response = await authApi.login(email.trim(), password);
      login(response.token, response.user);
      router.replace(safeNextPath(next) as never);
    } catch (e) {
      setError(e instanceof ApiError && e.status === 401 ? 'Email ou mot de passe incorrect.' : (e as Error).message);
    } finally {
      setLoading(false);
    }
  };

  return (
    <AuthScreen title="Connexion" subtitle="Retrouve ta progression sur tous tes appareils." error={error} notice={notice}>
      <AppInput
        placeholder="Email"
        value={email}
        onChangeText={setEmail}
        autoCapitalize="none"
        autoComplete="email"
        keyboardType="email-address"
      />
      <AppInput
        placeholder="Mot de passe"
        value={password}
        onChangeText={setPassword}
        secureTextEntry
        autoComplete="current-password"
        onSubmitEditing={submit}
      />
      <AppButton label={loading ? 'Connexion...' : 'Se connecter'} onPress={submit} disabled={loading || !email || !password} />
      <ThemedText type="link" onPress={() => router.push('/mot-de-passe-oublie')}>
        Mot de passe oublié ?
      </ThemedText>
    </AuthScreen>
  );
}
