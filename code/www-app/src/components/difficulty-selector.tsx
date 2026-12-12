import { useCallback, useRef, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { AppButton } from '@/components/ui/app-button';
import { Radius, Spacing } from '@/constants/theme';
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

export function DifficultySelector() {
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
          <ThemedText type="small" themeColor="textSecondary">
            {error ?? 'Chargement impossible'}
          </ThemedText>
          <AppButton label="Réessayer" small variant="secondary" onPress={load} />
        </View>
      );
    }
    return (
      <ThemedText type="small" themeColor="textSecondary">
        Chargement…
      </ThemedText>
    );
  }

  const state = selectorState(data.nextShipment, now);
  if (state.kind === 'unavailable') {
    return (
      <ThemedText type="small" themeColor="textSecondary">
        {state.message}
      </ThemedText>
    );
  }

  const disabled = state.kind === 'locked' || saving;

  return (
    <View style={styles.container}>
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
              styles.option,
              { backgroundColor: theme.backgroundElement },
              disabled && { opacity: 0.5 },
              selected && { borderColor: theme.brand, borderWidth: 1.5, backgroundColor: theme.brandSoft },
            ]}>
            <View style={[styles.radio, { borderColor: selected ? theme.brand : theme.textSecondary }]}>
              {selected && <View style={[styles.radioDot, { backgroundColor: theme.brand }]} />}
            </View>
            <View style={styles.texts}>
              <ThemedText type="smallBold" style={selected ? { color: theme.brand } : undefined}>
                {DifficultyLabels[option]}
              </ThemedText>
              <ThemedText type="small" themeColor="textSecondary" style={styles.description}>
                {DifficultyDescriptions[option]}
              </ThemedText>
            </View>
          </Pressable>
        );
      })}
      {saveError && (
        <ThemedText type="small" style={{ color: theme.brandDeep }}>
          {saveError}
        </ThemedText>
      )}
      <ThemedText type="small" themeColor="textSecondary" style={styles.note}>
        {state.message}
      </ThemedText>
    </View>
  );
}

const styles = StyleSheet.create({
  container: {
    gap: Spacing.two,
  },
  option: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: Spacing.three,
    borderRadius: Radius.lg,
    padding: Spacing.three,
  },
  radio: {
    width: 20,
    height: 20,
    borderRadius: Radius.full,
    borderWidth: 2,
    alignItems: 'center',
    justifyContent: 'center',
  },
  radioDot: {
    width: 10,
    height: 10,
    borderRadius: Radius.full,
  },
  texts: {
    flex: 1,
    gap: 1,
  },
  description: {
    fontSize: 12,
    lineHeight: 16,
  },
  note: {
    fontSize: 12,
    marginTop: Spacing.one,
  },
});
