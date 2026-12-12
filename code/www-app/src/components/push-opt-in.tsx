import { useCallback, useEffect, useState } from 'react';
import { Bell } from 'lucide-react-native';
import { Platform, Pressable, StyleSheet, View } from 'react-native';

import { ThemedText } from '@/components/themed-text';
import { AppButton } from '@/components/ui/app-button';
import { ToggleSwitch } from '@/components/ui/toggle-switch';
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
  const { state, busy, enable, disable } = usePushState();
  if (state === 'unsupported' || state === 'disabled') return null;

  return (
    <View>
      <View style={styles.prefRow}>
        <View style={styles.prefTexts}>
          <ThemedText type="smallBold">Notifications sur cet appareil</ThemedText>
          <ThemedText type="caption">Reçois les alertes même quand l’app est fermée</ThemedText>
        </View>
        <ToggleSwitch
          label="Notifications sur cet appareil"
          value={state === 'subscribed'}
          disabled={busy || state === 'denied' || state === 'install-required'}
          onValueChange={(value) => (value ? enable() : disable())}
        />
      </View>
      {state === 'denied' && (
        <ThemedText type="caption" style={styles.help}>
          Les notifications sont bloquées dans les réglages de ton navigateur.
        </ThemedText>
      )}
      {state === 'install-required' && (
        <ThemedText type="caption" style={styles.help}>
          {INSTALL_HINT}
        </ThemedText>
      )}
    </View>
  );
}

function usePushOptIn() {
  const push = usePushState();
  const points = useProgressionStore((s) => s.progress?.points ?? 0);
  const [dismissed, setDismissed] = useState(() => isPushOptInDismissed());

  const close = () => {
    dismissPushOptIn();
    setDismissed(true);
  };

  return { ...push, offer: canOfferPush(push.state, points > 0, dismissed), close };
}

export function PushOptInCard() {
  const theme = useTheme();
  const { state, busy, enable, offer, close } = usePushOptIn();

  if (!offer) return null;

  return (
    <View style={[styles.card, { backgroundColor: theme.surfaceBlue }]}>
      <View style={[styles.cardIcon, { backgroundColor: theme.backgroundElement }]}>
        <Bell size={20} color={theme.text} />
      </View>
      <View style={styles.cardTexts}>
        <ThemedText type="defaultBold">Reste au courant de ta box</ThemedText>
        <ThemedText type="small">
          {state === 'install-required'
            ? INSTALL_HINT
            : 'Autorise les notifications de ton navigateur pour être prévenu(e) même quand MyHobbees est fermé.'}
        </ThemedText>
      </View>
      <View style={styles.cardActions}>
        {state === 'idle' && <AppButton label="Activer" variant="secondary" disabled={busy} onPress={enable} />}
        <Pressable accessibilityRole="button" onPress={close} hitSlop={8} style={styles.later}>
          <ThemedText type="smallBold" color={theme.brandDeep}>
            Plus tard
          </ThemedText>
        </Pressable>
      </View>
    </View>
  );
}

export function PushOptInBanner() {
  const theme = useTheme();
  const { state, busy, enable, offer, close } = usePushOptIn();

  if (!offer) return null;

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
  prefRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    paddingVertical: 10,
  },
  prefTexts: {
    flex: 1,
  },
  help: {
    paddingBottom: 6,
  },
  card: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    alignItems: 'center',
    gap: 16,
    borderRadius: 20,
    paddingVertical: 16,
    paddingHorizontal: 20,
  },
  cardIcon: {
    width: 44,
    height: 44,
    borderRadius: Radius.full,
    alignItems: 'center',
    justifyContent: 'center',
  },
  cardActions: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
  },
  later: {
    height: 40,
    justifyContent: 'center',
  },
  cardTexts: {
    flex: 1,
    minWidth: 240,
    gap: 2,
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
