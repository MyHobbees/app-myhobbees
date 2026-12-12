import { useRouter } from 'expo-router';
import { useState } from 'react';

import { AuthScreen } from '@/components/auth-screen';
import { ThemedText } from '@/components/themed-text';
import { AppButton } from '@/components/ui/app-button';
import { AppInput } from '@/components/ui/app-input';
import { authApi } from '@/lib/api';

export default function ForgotPasswordScreen() {
  const router = useRouter();
  const [email, setEmail] = useState('');
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const submit = async () => {
    if (loading) return;
    setLoading(true);
    setError(null);
    try {
      const response = await authApi.requestPasswordReset(email.trim());
      setMessage(response.message);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setLoading(false);
    }
  };

  return (
    <AuthScreen
      title="Mot de passe oublié"
      subtitle="Nous t'envoyons un lien pour choisir un nouveau mot de passe."
      error={error}
      notice={message}>
      <AppInput
        placeholder="Email"
        value={email}
        onChangeText={setEmail}
        autoCapitalize="none"
        autoComplete="email"
        keyboardType="email-address"
        onSubmitEditing={submit}
      />
      <AppButton label={loading ? 'Envoi...' : 'Envoyer le lien'} onPress={submit} disabled={loading || !email} />
      <ThemedText type="link" onPress={() => router.replace('/connexion')}>
        Retour à la connexion
      </ThemedText>
    </AuthScreen>
  );
}
