import { useCallback, useEffect, useState } from 'react';
import { Platform, StyleSheet, Switch, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { AppButton } from '@/components/ui/app-button';
import { Radius, Spacing } from '@/constants/theme';
import { useTheme } from '@/hooks/use-theme';
import {
  canOfferPush,
  disablePush,
  dismissPushOptIn,
  enablePush,
  getPushState,
  isPushOptInDismissed,
  type PushState,
} from '@/lib/web-push';
import { useProgressionStore } from '@/stores/use-progression-store';

const INSTALL_HINT =
  "Sur iPhone et iPad, ajoute d'abord l'app à l'écran d'accueil (Partager, puis « Sur l'écran d'accueil »), puis rouvre-la pour activer les notifications.";

function usePushState() {
  const [state, setState] = useState<PushState>('unsupported');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (Platform.OS !== 'web') return;
    let active = true;
    getPushState()
      .then((next) => active && setState(next))
      .catch(() => {});
    return () => {
      active = false;
    };
  }, []);

  const run = useCallback(async (action: () => Promise<PushState>) => {
    setBusy(true);
    try {
      setState(await action());
    } catch {
      setState(await getPushState().catch(() => 'unsupported' as PushState));
    } finally {
      setBusy(false);
    }
  }, []);

  return {
    state,
    busy,
    enable: () => run(enablePush),
    disable: () => run(disablePush),
  };
}

export function PushPreference() {
  const theme = useTheme();
  const { state, busy, enable, disable } = usePushState();
  if (state === 'unsupported' || state === 'disabled') return null;

  return (
    <View>
      <View style={[styles.row, { backgroundColor: theme.backgroundElement }]}>
        <ThemedText type="small">Notifications sur cet appareil</ThemedText>
        <Switch
          value={state === 'subscribed'}
          disabled={busy || state === 'denied' || state === 'install-required'}
          onValueChange={(value) => (value ? enable() : disable())}
          trackColor={{ true: theme.brand }}
        />
      </View>
      {state === 'denied' && (
        <ThemedText type="small" themeColor="textSecondary" style={styles.help}>
          Les notifications sont bloquées dans les réglages de ton navigateur.
        </ThemedText>
      )}
      {state === 'install-required' && (
        <ThemedText type="small" themeColor="textSecondary" style={styles.help}>
          {INSTALL_HINT}
        </ThemedText>
      )}
    </View>
  );
}

export function PushOptInBanner() {
  const theme = useTheme();
  const { state, busy, enable } = usePushState();
  const points = useProgressionStore((s) => s.progress?.points ?? 0);
  const [dismissed, setDismissed] = useState(() => isPushOptInDismissed());

  if (!canOfferPush(state, points > 0, dismissed)) return null;

  const close = () => {
    dismissPushOptIn();
    setDismissed(true);
  };

  return (
    <View style={[styles.banner, { backgroundColor: theme.brandSoft }]}>
      <ThemedText type="smallBold">Reste au courant de ta box</ThemedText>
      <ThemedText type="small" themeColor="textSecondary">
        {state === 'install-required'
          ? INSTALL_HINT
          : "Reçois une notification quand ta box part, quand on te répond et pour tes rappels, même l'app fermée."}
      </ThemedText>
      <View style={styles.actions}>
        {state === 'idle' && <AppButton label="Activer" small disabled={busy} onPress={enable} />}
        <AppButton label="Plus tard" small variant="ghost" onPress={close} />
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    borderRadius: Radius.lg,
    paddingHorizontal: Spacing.three,
    paddingVertical: Spacing.two,
    marginTop: Spacing.two,
  },
  help: {
    marginTop: Spacing.two,
  },
  banner: {
    borderRadius: Radius.lg,
    padding: Spacing.three,
    gap: Spacing.two,
  },
  actions: {
    flexDirection: 'row',
    gap: Spacing.two,
  },
});
