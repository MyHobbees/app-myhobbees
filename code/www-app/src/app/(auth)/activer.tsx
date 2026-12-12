import { useLocalSearchParams, useRouter } from 'expo-router';
import { useState } from 'react';

import { AuthScreen } from '@/components/auth-screen';
import { AppButton } from '@/components/ui/app-button';
import { AppInput } from '@/components/ui/app-input';
import { ApiError, authApi } from '@/lib/api';
import { PASSWORD_MAX, PASSWORD_MIN, validatePassword } from '@/lib/password';
import { useAuthStore } from '@/stores/use-auth-store';

export default function ActivateScreen() {
  const router = useRouter();
  const { token } = useLocalSearchParams<{ token?: string }>();
  const login = useAuthStore((s) => s.login);
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [activated, setActivated] = useState(false);

  const submit = async () => {
    if (loading) return;
    const invalid = validatePassword(password, confirm);
    if (invalid) {
      setError(invalid);
      return;
    }
    setLoading(true);
    setError(null);
    try {
      if (!activated) {
        await authApi.activate(String(token), password);
        setActivated(true);
      }
      const response = await authApi.login(email.trim(), password);
      login(response.token, response.user);
      router.replace('/');
    } catch (e) {
      setError(
        activated && e instanceof ApiError && e.status === 401
          ? 'Compte activé, mais email ou mot de passe incorrect. Vérifie ton email.'
          : (e as Error).message,
      );
    } finally {
      setLoading(false);
    }
  };

  if (!token) {
    return (
      <AuthScreen title="Lien invalide" error="Ce lien d'activation est incomplet. Ouvre à nouveau le lien reçu par email.">
        <AppButton label="Aller à la connexion" onPress={() => router.replace('/connexion')} />
      </AuthScreen>
    );
  }

  return (
    <AuthScreen
      title="Active ton compte"
      subtitle={`Choisis ton mot de passe (${PASSWORD_MIN} à ${PASSWORD_MAX} caractères).`}
      error={error}>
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
        autoComplete="new-password"
        editable={!activated}
      />
      <AppInput
        placeholder="Confirmer le mot de passe"
        value={confirm}
        onChangeText={setConfirm}
        secureTextEntry
        autoComplete="new-password"
        editable={!activated}
        onSubmitEditing={submit}
      />
      <AppButton
        label={loading ? 'Activation...' : activated ? 'Se connecter' : 'Activer mon compte'}
        onPress={submit}
        disabled={loading || !email || !password}
      />
    </AuthScreen>
  );
}
