import { useState } from 'react';
import { Modal, Pressable, StyleSheet, Text, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { AppButton } from '@/components/ui/app-button';
import { AppInput } from '@/components/ui/app-input';
import { StarRating } from '@/components/ui/star-rating';
import { Radius, Spacing } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { useTheme } from '@/hooks/use-theme';

type RatingModalProps = {
  visible: boolean;
  boxTitle: string;
  title?: string;
  initialStars?: number;
  initialComment?: string;
  onSubmit: (stars: number, comment: string) => Promise<void> | void;
  onClose: () => void;
};

export function RatingModal({ visible, onClose, ...sheet }: RatingModalProps) {
  const desktop = useIsDesktop();
  return (
    <Modal visible={visible} transparent animationType={desktop ? 'fade' : 'slide'} onRequestClose={onClose}>
      {visible ? <RatingSheet {...sheet} onClose={onClose} /> : null}
    </Modal>
  );
}

function RatingSheet({
  boxTitle,
  title = 'Tutoriel terminé, bravo !',
  initialStars = 0,
  initialComment = '',
  onSubmit,
  onClose,
}: Omit<RatingModalProps, 'visible'>) {
  const theme = useTheme();
  const [stars, setStars] = useState(initialStars);
  const [comment, setComment] = useState(initialComment);
  const [submitted, setSubmitted] = useState(false);
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function submit() {
    setSending(true);
    setError(null);
    try {
      await onSubmit(stars, comment);
      setSubmitted(true);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Erreur');
    } finally {
      setSending(false);
    }
  }

  return (
    <View style={styles.backdrop}>
      <View style={[styles.sheet, { backgroundColor: theme.background }]}>
        {submitted ? (
          <View style={styles.thanks}>
            <Text style={styles.thanksEmoji}>🎉</Text>
            <ThemedText type="subtitle" style={styles.thanksTitle}>
              Merci !
            </ThemedText>
            <ThemedText type="small" themeColor="textSecondary" style={styles.center}>
              Votre avis nous aide à composer les prochaines box.
            </ThemedText>
            <AppButton label="Fermer" onPress={onClose} style={styles.fullWidth} />
          </View>
        ) : (
          <>
            <Text style={styles.headerEmoji}>🏆</Text>
            <ThemedText type="smallBold" style={styles.title}>
              {title}
            </ThemedText>
            <ThemedText type="small" themeColor="textSecondary" style={styles.center}>
              Que pensez-vous de la box « {boxTitle} » ?
            </ThemedText>
            <View style={styles.stars}>
              <StarRating value={stars} onChange={setStars} />
            </View>
            <AppInput
              value={comment}
              onChangeText={setComment}
              placeholder="Un commentaire ? (facultatif)"
              multiline
              style={styles.input}
            />
            <AppButton
              label="Envoyer mon avis"
              disabled={stars === 0 || sending}
              onPress={() => void submit()}
              style={styles.fullWidth}
            />
            {error ? (
              <ThemedText type="small" style={styles.center}>
                {error}
              </ThemedText>
            ) : null}
            <Pressable onPress={onClose} hitSlop={8}>
              <ThemedText type="small" themeColor="textSecondary" style={styles.center}>
                Plus tard
              </ThemedText>
            </Pressable>
          </>
        )}
      </View>
    </View>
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
  headerEmoji: {
    fontSize: 40,
  },
  title: {
    fontSize: 18,
  },
  center: {
    textAlign: 'center',
  },
  stars: {
    marginVertical: Spacing.one,
  },
  input: {
    width: '100%',
    minHeight: 72,
  },
  fullWidth: {
    alignSelf: 'stretch',
  },
  thanks: {
    alignItems: 'center',
    gap: Spacing.three,
  },
  thanksEmoji: {
    fontSize: 48,
  },
  thanksTitle: {
    fontSize: 24,
    lineHeight: 32,
  },
});
