import { PartyPopper, Star, Trophy, X } from 'lucide-react-native';
import { useState } from 'react';
import { Modal, Pressable, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { ThemedText } from '@/components/themed-text';
import { AppInput } from '@/components/ui/app-input';
import { IconButton } from '@/components/ui/icon-button';
import { AppButton } from '@/components/ui/app-button';
import { Badge } from '@/components/ui/badge';
import { Palette, Radius } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { useTheme } from '@/hooks/use-theme';
import { ratingWord } from '@/lib/community';

type RatingModalProps = {
  visible: boolean;
  boxTitle: string;
  boxCompleted?: boolean;
  rewards?: { xp: number; badges: string[] };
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
  boxCompleted,
  rewards,
  title = boxCompleted ? 'Bravo, box terminée !' : 'Tutoriel terminé, bravo !',
  initialStars = 0,
  initialComment = '',
  onSubmit,
  onClose,
}: Omit<RatingModalProps, 'visible'>) {
  const desktop = useIsDesktop();
  const insets = useSafeAreaInsets();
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

  const sheetStyle = [
    desktop ? styles.dialog : [styles.sheet, { paddingBottom: Math.max(insets.bottom, 12) + 24 }],
    { backgroundColor: theme.backgroundElement },
  ];
  const starSize = desktop ? 40 : 38;

  return (
    <View style={[styles.backdrop, desktop ? styles.backdropDesktop : styles.backdropMobile]}>
      {!desktop && <Pressable accessibilityLabel="Fermer" onPress={onClose} style={StyleSheet.absoluteFill} />}
      <View accessibilityViewIsModal role="dialog" style={sheetStyle}>
        {desktop ? (
          <View style={styles.close}>
            <IconButton icon={X} tone="cream" label="Fermer" onPress={onClose} />
          </View>
        ) : (
          <View style={[styles.handle, { backgroundColor: theme.border }]} />
        )}

        {submitted ? (
          <>
            <View style={[styles.medal, desktop && styles.medalDesktop]}>
              <PartyPopper size={desktop ? 40 : 36} color={Palette.ink} />
            </View>
            <ThemedText type={desktop ? 'subtitle' : 'h4'} style={styles.center}>
              Merci !
            </ThemedText>
            <ThemedText type="small" style={styles.center}>
              Ton avis nous aide à composer les prochaines box.
            </ThemedText>
            <AppButton label="Fermer" onPress={onClose} size="lg" style={[styles.fullWidth]} />
          </>
        ) : (
          <>
            <View style={styles.head}>
              <View style={[styles.medal, desktop && styles.medalDesktop]}>
                <Trophy size={desktop ? 40 : 36} color={Palette.ink} />
              </View>
              <ThemedText type={desktop ? 'subtitle' : 'h4'} style={styles.center}>
                {title}
              </ThemedText>
              {rewards && (rewards.xp > 0 || rewards.badges.length > 0) ? (
                <View style={styles.rewards}>
                  {rewards.xp > 0 ? <Badge label={`+${rewards.xp} points`} tone="blue" /> : null}
                  {rewards.badges.map((badge) => (
                    <Badge key={badge} label={`Badge ${badge} débloqué`} tone="pink" />
                  ))}
                </View>
              ) : null}
            </View>

            <View style={styles.ratingBlock}>
              <ThemedText type={desktop ? 'h5' : 'h5'} style={styles.center}>
                Qu’as-tu pensé de la box {boxTitle} ?
              </ThemedText>
              <View accessibilityRole="radiogroup" style={styles.stars}>
                {[1, 2, 3, 4, 5].map((star) => (
                  <Pressable
                    key={star}
                    accessibilityRole="radio"
                    accessibilityLabel={`${star} ${star > 1 ? 'étoiles' : 'étoile'}`}
                    accessibilityState={{ checked: star === stars }}
                    onPress={() => setStars(star)}
                    style={styles.star}>
                    <Star
                      size={starSize}
                      color={Palette.yellow700}
                      fill={star <= stars ? Palette.yellow500 : 'none'}
                      strokeWidth={1.75}
                    />
                  </Pressable>
                ))}
              </View>
              <ThemedText type="small" style={styles.word}>
                {ratingWord(stars)}
              </ThemedText>
            </View>

            <View style={styles.commentBlock}>
              <ThemedText type="smallBold">Ton commentaire (facultatif)</ThemedText>
              <AppInput
                value={comment}
                onChangeText={setComment}
                placeholder="Ce que tu as aimé, ce qui t’a posé problème…"
                multiline
                tone="cream"
                radius={Radius.card}
                style={styles.comment}
              />
            </View>

            {error ? (
              <ThemedText type="small" color={theme.brandDeep} style={styles.center}>
                {error}
              </ThemedText>
            ) : null}

            {desktop ? (
              <View style={styles.desktopActions}>
                <AppButton label="Plus tard" variant="outline" onPress={onClose} />
                <AppButton label="Envoyer mon avis" disabled={stars === 0 || sending} onPress={() => void submit()} />
              </View>
            ) : (
              <View style={styles.mobileActions}>
                <AppButton
                  label="Envoyer mon avis"
                  disabled={stars === 0 || sending}
                  onPress={() => void submit()}
                  size="lg"
                  style={styles.fullWidth}
                />
                <Pressable accessibilityRole="button" onPress={onClose} hitSlop={8} style={styles.later}>
                  <ThemedText type="smallBold" color={theme.brandDeep}>
                    Plus tard
                  </ThemedText>
                </Pressable>
              </View>
            )}
          </>
        )}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  backdrop: {
    flex: 1,
    backgroundColor: 'rgba(0,0,0,0.5)',
  },
  backdropMobile: {
    justifyContent: 'flex-end',
  },
  backdropDesktop: {
    alignItems: 'center',
    justifyContent: 'center',
    padding: 24,
  },
  sheet: {
    borderTopLeftRadius: Radius.sheet,
    borderTopRightRadius: Radius.sheet,
    paddingTop: 12,
    paddingHorizontal: 24,
    gap: 18,
    alignItems: 'center',
  },
  dialog: {
    width: '100%',
    maxWidth: 520,
    borderRadius: Radius.sheet,
    paddingTop: 36,
    paddingBottom: 32,
    paddingHorizontal: 40,
    gap: 20,
    alignItems: 'center',
  },
  close: {
    position: 'absolute',
    top: 16,
    right: 16,
  },
  handle: {
    width: 40,
    height: 4,
    borderRadius: Radius.full,
  },
  head: {
    alignItems: 'center',
    gap: 10,
  },
  rewards: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    justifyContent: 'center',
    gap: 6,
  },
  medal: {
    width: 72,
    height: 72,
    borderRadius: Radius.full,
    backgroundColor: Palette.yellow500,
    alignItems: 'center',
    justifyContent: 'center',
  },
  medalDesktop: {
    width: 80,
    height: 80,
  },
  center: {
    textAlign: 'center',
  },
  ratingBlock: {
    alignItems: 'center',
    gap: 10,
    alignSelf: 'stretch',
  },
  stars: {
    flexDirection: 'row',
    gap: 4,
  },
  star: {
    width: 48,
    height: 48,
    alignItems: 'center',
    justifyContent: 'center',
  },
  word: {
    height: 20,
    textAlign: 'center',
  },
  commentBlock: {
    alignSelf: 'stretch',
    gap: 6,
  },
  comment: {
    minHeight: 84,
  },
  fullWidth: {
    alignSelf: 'stretch',
  },
  mobileActions: {
    alignSelf: 'stretch',
    alignItems: 'center',
    gap: 8,
  },
  later: {
    height: 40,
    justifyContent: 'center',
  },
  desktopActions: {
    alignSelf: 'stretch',
    flexDirection: 'row',
    justifyContent: 'flex-end',
    gap: 10,
  },
});
