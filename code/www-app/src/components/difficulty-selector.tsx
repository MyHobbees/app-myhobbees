import { Truck } from 'lucide-react-native';
import { useCallback, useRef, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';

import { CText } from '@/components/community/c-text';
import { PillButton } from '@/components/community/pill-button';
import { CommunityColors, CommunityRadius } from '@/constants/community-style';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import {
  DifficultyDescriptions,
  DifficultyLabels,
  difficultyOptions,
  difficultyToLevel,
  selectorState,
  type Difficulty,
} from '@/lib/difficulty';
import { useShipments } from '@/stores/use-shipments-store';

const shortLabels: Record<Difficulty, string> = {
  decouverte: 'Découverte',
  niveau1: 'Intermédiaire',
  approfondissement: 'Approfondi',
};

export function DifficultySelector() {
  const desktop = useIsDesktop();
  const { data, status, error, load, changeNextBoxLevel } = useShipments();
  const [now] = useState(() => Date.now());
  const inFlight = useRef(false);
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<string | null>(null);

  const choose = useCallback(
    async (option: Difficulty) => {
      if (inFlight.current) return;
      inFlight.current = true;
      setSaving(true);
      setSaveError(null);
      const failure = await changeNextBoxLevel(difficultyToLevel(option));
      setSaveError(failure);
      setSaving(false);
      inFlight.current = false;
    },
    [changeNextBoxLevel],
  );

  if (!data) {
    if (status === 'error') {
      return (
        <View style={styles.container}>
          <CText variant="small">{error ?? 'Chargement impossible'}</CText>
          <PillButton label="Réessayer" variant="secondary" onPress={load} style={styles.retry} />
        </View>
      );
    }
    return <CText variant="small">Chargement…</CText>;
  }

  const state = selectorState(data.nextShipment, now);
  if (state.kind === 'unavailable') {
    return <CText variant="small">{state.message}</CText>;
  }

  const disabled = state.kind === 'locked' || saving;

  const options = desktop ? (
    <View accessibilityRole="radiogroup" style={styles.cards}>
      {difficultyOptions.map((option) => {
        const selected = option === state.selected;
        return (
          <Pressable
            key={option}
            disabled={disabled}
            accessibilityRole="radio"
            accessibilityState={{ checked: selected, disabled }}
            onPress={() => !selected && void choose(option)}
            style={[styles.card, selected ? styles.cardOn : styles.cardOff, disabled && styles.disabled]}>
            <CText variant="h5">{DifficultyLabels[option]}</CText>
            <CText variant="small">{DifficultyDescriptions[option]}</CText>
          </Pressable>
        );
      })}
    </View>
  ) : (
    <View accessibilityRole="radiogroup" style={styles.segments}>
      {difficultyOptions.map((option) => {
        const selected = option === state.selected;
        return (
          <Pressable
            key={option}
            disabled={disabled}
            accessibilityRole="radio"
            accessibilityLabel={DifficultyLabels[option]}
            accessibilityState={{ checked: selected, disabled }}
            onPress={() => !selected && void choose(option)}
            style={[styles.segment, selected && styles.segmentOn, disabled && styles.disabled]}>
            <CText variant={selected ? 'smallStrong' : 'small'} style={styles.segmentLabel} numberOfLines={1}>
              {shortLabels[option]}
            </CText>
          </Pressable>
        );
      })}
    </View>
  );

  return (
    <View style={styles.container}>
      {options}
      {saveError && (
        <CText variant="small" color={CommunityColors.red700}>
          {saveError}
        </CText>
      )}
      <View style={[styles.note, desktop && styles.noteDesktop]}>
        <Truck size={20} color={CommunityColors.blue700} />
        <CText variant="small" style={styles.noteText}>
          {state.message}
        </CText>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  container: {
    gap: 12,
  },
  retry: {
    alignSelf: 'flex-start',
  },
  segments: {
    flexDirection: 'row',
    gap: 4,
    padding: 4,
    borderRadius: CommunityRadius.pill,
    backgroundColor: CommunityColors.cream,
  },
  segment: {
    flex: 1,
    height: 40,
    borderRadius: CommunityRadius.pill,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: 4,
  },
  segmentOn: {
    backgroundColor: CommunityColors.buttonYellow,
  },
  segmentLabel: {
    fontSize: 13,
  },
  cards: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 10,
  },
  card: {
    flexGrow: 1,
    flexBasis: 180,
    gap: 4,
    paddingVertical: 14,
    paddingHorizontal: 16,
    borderRadius: 18,
    borderWidth: 2,
  },
  cardOn: {
    backgroundColor: CommunityColors.yellow100,
    borderColor: CommunityColors.yellow700,
  },
  cardOff: {
    backgroundColor: CommunityColors.white,
    borderColor: CommunityColors.yellow500,
  },
  disabled: {
    opacity: 0.5,
  },
  note: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    backgroundColor: CommunityColors.blue100,
    borderRadius: 12,
    paddingVertical: 10,
    paddingHorizontal: 12,
  },
  noteDesktop: {
    borderRadius: 14,
    paddingVertical: 12,
    paddingHorizontal: 14,
  },
  noteText: {
    flex: 1,
  },
});
