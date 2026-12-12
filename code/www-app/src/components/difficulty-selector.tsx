import { Truck } from 'lucide-react-native';
import { useCallback, useRef, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { AppButton } from '@/components/ui/app-button';
import { Palette, Radius } from '@/constants/theme';
import { useIsDesktop } from '@/hooks/use-is-desktop';
import { useTheme } from '@/hooks/use-theme';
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
  const theme = useTheme();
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
          <ThemedText type="small">{error ?? 'Chargement impossible'}</ThemedText>
          <AppButton label="Réessayer" variant="secondary" onPress={load} style={styles.retry} />
        </View>
      );
    }
    return <ThemedText type="small">Chargement…</ThemedText>;
  }

  const state = selectorState(data.nextShipment, now);
  if (state.kind === 'unavailable') {
    return <ThemedText type="small">{state.message}</ThemedText>;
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
            style={[
              styles.card,
              selected
                ? { backgroundColor: theme.surfaceYellow, borderColor: theme.warning }
                : { backgroundColor: theme.backgroundElement, borderColor: theme.outline },
              disabled && styles.disabled,
            ]}>
            <ThemedText type="h5">{DifficultyLabels[option]}</ThemedText>
            <ThemedText type="small">{DifficultyDescriptions[option]}</ThemedText>
          </Pressable>
        );
      })}
    </View>
  ) : (
    <View accessibilityRole="radiogroup" style={[styles.segments, { backgroundColor: theme.background }]}>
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
            style={[styles.segment, selected && { backgroundColor: theme.primary }, disabled && styles.disabled]}>
            <ThemedText
              type={selected ? 'smallBold' : 'small'}
              style={[styles.segmentLabel, selected && { color: Palette.ink }]}
              numberOfLines={1}>
              {shortLabels[option]}
            </ThemedText>
          </Pressable>
        );
      })}
    </View>
  );

  return (
    <View style={styles.container}>
      {options}
      {saveError && (
        <ThemedText type="small" color={theme.brandDeep}>
          {saveError}
        </ThemedText>
      )}
      <View style={[styles.note, desktop && styles.noteDesktop, { backgroundColor: theme.surfaceBlue }]}>
        <Truck size={20} color={theme.onSurfaceBlue} />
        <ThemedText type="small" style={styles.noteText}>
          {state.message}
        </ThemedText>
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
    borderRadius: Radius.full,
  },
  segment: {
    flex: 1,
    height: 40,
    borderRadius: Radius.full,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: 4,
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
  disabled: {
    opacity: 0.5,
  },
  note: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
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
