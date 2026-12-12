import { useState } from 'react';
import { Modal, Pressable, StyleSheet, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { AppButton } from '@/components/ui/app-button';
import { AppInput } from '@/components/ui/app-input';
import { Radius, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import { forumApi, reportReasons, type LikeTarget, type ReportReason } from '@/lib/forum-api';

export type ReportTarget = { type: LikeTarget; id: number };

type ReportModalProps = {
  target: ReportTarget | null;
  onClose: () => void;
};

export function ReportModal({ target, onClose }: ReportModalProps) {
  const theme = useTheme();
  const [reason, setReason] = useState<ReportReason | null>(null);
  const [details, setDetails] = useState('');
  const [sending, setSending] = useState(false);
  const [sent, setSent] = useState(false);
  const [error, setError] = useState<string | null>(null);

  function close() {
    setReason(null);
    setDetails('');
    setSent(false);
    setError(null);
    onClose();
  }

  async function submit() {
    if (!target || !reason || sending) return;
    setSending(true);
    setError(null);
    try {
      await forumApi.reportContent({
        targetType: target.type,
        targetId: target.id,
        reason,
        details: details.trim() || undefined,
      });
      setSent(true);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Envoi impossible');
    } finally {
      setSending(false);
    }
  }

  return (
    <Modal visible={target !== null} transparent animationType="fade" onRequestClose={close}>
      <View style={styles.backdrop}>
        <View style={[styles.sheet, { backgroundColor: theme.background }]}>
          {sent ? (
            <>
              <ThemedText type="smallBold" style={styles.title}>
                Merci pour votre signalement
              </ThemedText>
              <ThemedText type="small" themeColor="textSecondary">
                Notre équipe va examiner ce contenu.
              </ThemedText>
              <AppButton label="Fermer" onPress={close} style={styles.fullWidth} />
            </>
          ) : (
            <>
              <ThemedText type="smallBold" style={styles.title}>
                Signaler ce contenu
              </ThemedText>
              <View style={styles.reasons}>
                {reportReasons.map((item) => (
                  <Pressable
                    key={item.id}
                    onPress={() => setReason(item.id)}
                    style={[
                      styles.reason,
                      { borderColor: reason === item.id ? theme.brand : theme.hairline },
                      reason === item.id && { backgroundColor: theme.brandSoft },
                    ]}>
                    <ThemedText type="small">{item.label}</ThemedText>
                  </Pressable>
                ))}
              </View>
              <AppInput
                value={details}
                onChangeText={setDetails}
                placeholder="Précisions (facultatif)"
                multiline
                maxLength={1000}
                style={styles.input}
              />
              {error && (
                <ThemedText type="small" style={{ color: theme.brand }}>
                  {error}
                </ThemedText>
              )}
              <AppButton
                label="Envoyer le signalement"
                disabled={!reason || sending}
                onPress={submit}
                style={styles.fullWidth}
              />
              <Pressable onPress={close} hitSlop={8}>
                <ThemedText type="small" themeColor="textSecondary">
                  Annuler
                </ThemedText>
              </Pressable>
            </>
          )}
        </View>
      </View>
    </Modal>
  );
}

const styles = StyleSheet.create({
  backdrop: {
    flex: 1,
    backgroundColor: 'rgba(0,0,0,0.55)',
    alignItems: 'center',
    justifyContent: 'center',
    padding: Spacing.four,
  },
  sheet: {
    width: '100%',
    maxWidth: 380,
    borderRadius: Radius.xl,
    padding: Spacing.four,
    alignItems: 'center',
    gap: Spacing.three,
  },
  title: {
    fontSize: 18,
  },
  reasons: {
    alignSelf: 'stretch',
    gap: Spacing.two,
  },
  reason: {
    borderWidth: 1.5,
    borderRadius: Radius.md,
    paddingVertical: Spacing.two,
    paddingHorizontal: Spacing.three,
  },
  input: {
    alignSelf: 'stretch',
    minHeight: 72,
  },
  fullWidth: {
    alignSelf: 'stretch',
  },
});
