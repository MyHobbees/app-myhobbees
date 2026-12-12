import { Platform } from 'react-native';

import { apiRequest } from '@/lib/api';

export type PushState = 'unsupported' | 'install-required' | 'disabled' | 'denied' | 'idle' | 'subscribed';

type PushConfig = { enabled: boolean; publicKey: string | null };

const CONFIG = '/v1/app/push-config';
const SUBSCRIPTIONS = '/v1/app/push-subscriptions';
const DISMISSED_KEY = 'push-opt-in-dismissed';

export function urlBase64ToUint8Array(value: string): Uint8Array<ArrayBuffer> {
  const padded = value + '='.repeat((4 - (value.length % 4)) % 4);
  const raw = atob(padded.replace(/-/g, '+').replace(/_/g, '/'));
  const out = new Uint8Array(new ArrayBuffer(raw.length));
  for (let i = 0; i < raw.length; i += 1) out[i] = raw.charCodeAt(i);
  return out;
}

export function isIosDevice(userAgent: string, maxTouchPoints = 0): boolean {
  return /iPhone|iPad|iPod/.test(userAgent) || (/Macintosh/.test(userAgent) && maxTouchPoints > 1);
}

export type PushEnvironment = {
  web: boolean;
  ios: boolean;
  standalone: boolean;
  apiSupported: boolean;
  permission: NotificationPermission | 'default';
  subscribed: boolean;
};

export function resolvePushState(env: PushEnvironment, serverEnabled: boolean): PushState {
  if (!env.web) return 'unsupported';
  if (env.ios && !env.standalone) return 'install-required';
  if (!env.apiSupported) return 'unsupported';
  if (!serverEnabled) return 'disabled';
  if (env.permission === 'denied') return 'denied';
  if (env.permission === 'granted' && env.subscribed) return 'subscribed';
  return 'idle';
}

export function canOfferPush(state: PushState, hasUsefulAction: boolean, dismissed: boolean): boolean {
  return hasUsefulAction && !dismissed && (state === 'idle' || state === 'install-required');
}

function browser() {
  const g = globalThis as {
    navigator?: Navigator & { standalone?: boolean };
    window?: Window;
    Notification?: typeof Notification;
  };
  return g;
}

function isStandalone(): boolean {
  const { navigator, window } = browser();
  if (navigator?.standalone) return true;
  return Boolean(window?.matchMedia?.('(display-mode: standalone)').matches);
}

function apiSupported(): boolean {
  const { navigator, window } = browser();
  return Boolean(navigator && 'serviceWorker' in navigator && window && 'PushManager' in window && 'Notification' in window);
}

async function currentSubscription(): Promise<PushSubscription | null> {
  const registration = await browser().navigator?.serviceWorker?.getRegistration();
  if (!registration) return null;
  return registration.pushManager.getSubscription();
}

async function serverConfig(): Promise<PushConfig> {
  try {
    return await apiRequest<PushConfig>(CONFIG);
  } catch {
    return { enabled: false, publicKey: null };
  }
}

export async function getPushState(): Promise<PushState> {
  if (Platform.OS !== 'web') return 'unsupported';
  const { navigator, Notification } = browser();
  const ios = isIosDevice(navigator?.userAgent ?? '', navigator?.maxTouchPoints ?? 0);
  const standalone = isStandalone();
  if (ios && !standalone) return 'install-required';
  if (!apiSupported()) return 'unsupported';
  const registration = await navigator?.serviceWorker?.getRegistration();
  if (!registration) return 'unsupported';
  const config = await serverConfig();
  const subscribed = (await registration.pushManager.getSubscription()) !== null;
  return resolvePushState(
    {
      web: true,
      ios,
      standalone,
      apiSupported: true,
      permission: Notification?.permission ?? 'default',
      subscribed,
    },
    config.enabled,
  );
}

export async function enablePush(): Promise<PushState> {
  if (Platform.OS !== 'web' || !apiSupported()) return getPushState();
  const permission = await browser().Notification!.requestPermission();
  if (permission !== 'granted') return getPushState();

  const config = await serverConfig();
  const registration = await browser().navigator!.serviceWorker.getRegistration();
  if (!config.enabled || !config.publicKey || !registration) return getPushState();

  const subscription =
    (await registration.pushManager.getSubscription()) ??
    (await registration.pushManager.subscribe({
      userVisibleOnly: true,
      applicationServerKey: urlBase64ToUint8Array(config.publicKey),
    }));
  const json = subscription.toJSON();
  await apiRequest(SUBSCRIPTIONS, {
    method: 'POST',
    body: { platform: 'web', endpoint: json.endpoint, keys: json.keys },
  });
  return 'subscribed';
}

export async function disablePush(): Promise<PushState> {
  if (Platform.OS !== 'web') return 'unsupported';
  const subscription = await currentSubscription();
  if (subscription) {
    const { endpoint } = subscription;
    await subscription.unsubscribe().catch(() => false);
    await apiRequest(SUBSCRIPTIONS, { method: 'DELETE', body: { endpoint } }).catch(() => {});
  }
  return getPushState();
}

export function isPushOptInDismissed(): boolean {
  try {
    return globalThis.localStorage?.getItem(DISMISSED_KEY) === '1';
  } catch {
    return false;
  }
}

export function dismissPushOptIn(): void {
  try {
    globalThis.localStorage?.setItem(DISMISSED_KEY, '1');
  } catch {}
}
