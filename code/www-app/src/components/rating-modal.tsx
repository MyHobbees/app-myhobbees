import { PartyPopper, Star, Trophy, X } from 'lucide-react-native';
import { useState } from 'react';
import { Modal, Pressable, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { CText } from '@/components/community/c-text';
import { CInput } from '@/components/community/form-field';
import { IconButton } from '@/components/community/icon-button';
import { PillButton } from '@/components/community/pill-button';
import { CommunityButtonSize, CommunityColors, CommunityRadius } from '@/constants/community-style';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { ratingWord } from '@/lib/community';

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
  const desktop = useIsDesktop();
  const insets = useSafeAreaInsets();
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

  const sheetStyle = desktop ? styles.dialog : [styles.sheet, { paddingBottom: Math.max(insets.bottom, 12) + 24 }];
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
          <View style={styles.handle} />
        )}

        {submitted ? (
          <>
            <View style={[styles.medal, desktop && styles.medalDesktop]}>
              <PartyPopper size={desktop ? 40 : 36} color={CommunityColors.ink} />
            </View>
            <CText variant={desktop ? 'h3' : 'h4'} style={styles.center}>
              Merci !
            </CText>
            <CText variant="small" style={styles.center}>
              Ton avis nous aide à composer les prochaines box.
            </CText>
            <PillButton label="Fermer" onPress={onClose} style={[CommunityButtonSize.large, styles.fullWidth]} />
          </>
        ) : (
          <>
            <View style={styles.head}>
              <View style={[styles.medal, desktop && styles.medalDesktop]}>
                <Trophy size={desktop ? 40 : 36} color={CommunityColors.ink} />
              </View>
              <CText variant={desktop ? 'h3' : 'h4'} style={styles.center}>
                {title}
              </CText>
            </View>

            <View style={styles.ratingBlock}>
              <CText variant={desktop ? 'h5' : 'h5'} style={styles.center}>
                Qu’as-tu pensé de la box {boxTitle} ?
              </CText>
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
                      color={CommunityColors.yellow700}
                      fill={star <= stars ? CommunityColors.yellow500 : 'none'}
                      strokeWidth={1.75}
                    />
                  </Pressable>
                ))}
              </View>
              <CText variant="small" style={styles.word}>
                {ratingWord(stars)}
              </CText>
            </View>

            <View style={styles.commentBlock}>
              <CText variant="smallStrong">Ton commentaire (facultatif)</CText>
              <CInput
                value={comment}
                onChangeText={setComment}
                placeholder="Ce que tu as aimé, ce qui t’a posé problème…"
                multiline
                tone="cream"
                radius={CommunityRadius.card}
                style={styles.comment}
              />
            </View>

            {error ? (
              <CText variant="small" color={CommunityColors.red700} style={styles.center}>
                {error}
              </CText>
            ) : null}

            {desktop ? (
              <View style={styles.desktopActions}>
                <PillButton label="Plus tard" variant="outline" onPress={onClose} />
                <PillButton label="Envoyer mon avis" disabled={stars === 0 || sending} onPress={() => void submit()} />
              </View>
            ) : (
              <View style={styles.mobileActions}>
                <PillButton
                  label="Envoyer mon avis"
                  disabled={stars === 0 || sending}
                  onPress={() => void submit()}
                  style={[CommunityButtonSize.large, styles.fullWidth]}
                />
                <Pressable accessibilityRole="button" onPress={onClose} hitSlop={8} style={styles.later}>
                  <CText variant="smallStrong" color={CommunityColors.red700}>
                    Plus tard
                  </CText>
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
    backgroundColor: CommunityColors.backdrop,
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
    backgroundColor: CommunityColors.white,
    borderTopLeftRadius: CommunityRadius.sheet,
    borderTopRightRadius: CommunityRadius.sheet,
    paddingTop: 12,
    paddingHorizontal: 24,
    gap: 18,
    alignItems: 'center',
  },
  dialog: {
    width: '100%',
    maxWidth: 520,
    backgroundColor: CommunityColors.white,
    borderRadius: CommunityRadius.sheet,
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
    borderRadius: CommunityRadius.pill,
    backgroundColor: CommunityColors.pink500,
  },
  head: {
    alignItems: 'center',
    gap: 10,
  },
  medal: {
    width: 72,
    height: 72,
    borderRadius: CommunityRadius.pill,
    backgroundColor: CommunityColors.yellow500,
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
