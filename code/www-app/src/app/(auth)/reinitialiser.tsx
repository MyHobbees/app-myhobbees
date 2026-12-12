import { useLocalSearchParams, useRouter } from 'expo-router';
import { useState } from 'react';

import { AuthScreen } from '@/components/auth-screen';
import { AppButton } from '@/components/ui/app-button';
import { AppInput } from '@/components/ui/app-input';
import { authApi } from '@/lib/api';
import { PASSWORD_MAX, PASSWORD_MIN, validatePassword } from '@/lib/password';

export default function ResetPasswordScreen() {
  const router = useRouter();
  const { token } = useLocalSearchParams<{ token?: string }>();
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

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
      await authApi.confirmPasswordReset(String(token), password);
      router.replace({ pathname: '/connexion', params: { reset: '1' } });
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setLoading(false);
    }
  };

  if (!token) {
    return (
      <AuthScreen title="Lien invalide" error="Ce lien de réinitialisation est incomplet. Demande-en un nouveau.">
        <AppButton label="Mot de passe oublié" onPress={() => router.replace('/mot-de-passe-oublie')} />
      </AuthScreen>
    );
  }

  return (
    <AuthScreen
      title="Nouveau mot de passe"
      subtitle={`Choisis ton mot de passe (${PASSWORD_MIN} à ${PASSWORD_MAX} caractères).`}
      error={error}>
      <AppInput
        placeholder="Mot de passe"
        value={password}
        onChangeText={setPassword}
        secureTextEntry
        autoComplete="new-password"
      />
      <AppInput
        placeholder="Confirmer le mot de passe"
        value={confirm}
        onChangeText={setConfirm}
        secureTextEntry
        autoComplete="new-password"
        onSubmitEditing={submit}
      />
      <AppButton label={loading ? 'Enregistrement...' : 'Enregistrer'} onPress={submit} disabled={loading || !password} />
    </AuthScreen>
  );
}
