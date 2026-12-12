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
  if (!serverEnabled) return 'disabled';
  if (env.ios && !env.standalone) return 'install-required';
  if (!env.apiSupported) return 'unsupported';
  if (env.permission === 'denied') return 'denied';
  if (env.permission === 'granted' && env.subscribed) return 'subscribed';
  return 'idle';
}

export function sameApplicationServerKey(current: ArrayBuffer | null, publicKey: string): boolean {
  if (!current) return false;
  const expected = urlBase64ToUint8Array(publicKey);
  const actual = new Uint8Array(current);
  return actual.length === expected.length && actual.every((byte, i) => byte === expected[i]);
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

const REGISTRATION_WAIT_MS = 4000;

async function findRegistration(): Promise<ServiceWorkerRegistration | null> {
  const container = browser().navigator?.serviceWorker;
  if (!container) return null;
  const existing = await container.getRegistration();
  if (existing) return existing;
  return Promise.race([
    container.ready,
    new Promise<null>((resolve) => setTimeout(() => resolve(null), REGISTRATION_WAIT_MS)),
  ]);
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

async function syncSubscription(subscription: PushSubscription): Promise<void> {
  const json = subscription.toJSON();
  await apiRequest(SUBSCRIPTIONS, {
    method: 'POST',
    body: { platform: 'web', endpoint: json.endpoint, keys: json.keys },
  });
}

async function usableSubscription(
  registration: ServiceWorkerRegistration,
  publicKey: string | null,
): Promise<PushSubscription | null> {
  const existing = await registration.pushManager.getSubscription();
  if (!existing || !publicKey) return existing;
  if (sameApplicationServerKey(existing.options.applicationServerKey, publicKey)) return existing;
  await existing.unsubscribe().catch(() => false);
  return null;
}

export async function getPushState(): Promise<PushState> {
  if (Platform.OS !== 'web') return 'unsupported';
  const { navigator, Notification } = browser();
  const config = await serverConfig();
  const ios = isIosDevice(navigator?.userAgent ?? '', navigator?.maxTouchPoints ?? 0);
  const standalone = isStandalone();
  const registration = config.enabled && apiSupported() ? await findRegistration() : null;
  const subscription = registration ? await usableSubscription(registration, config.publicKey) : null;
  const permission = Notification?.permission ?? 'default';
  if (subscription && permission === 'granted') void syncSubscription(subscription).catch(() => {});
  return resolvePushState(
    {
      web: true,
      ios,
      standalone,
      apiSupported: registration !== null,
      permission,
      subscribed: subscription !== null,
    },
    config.enabled,
  );
}

export async function enablePush(): Promise<PushState> {
  if (Platform.OS !== 'web' || !apiSupported()) return getPushState();
  const permission = await browser().Notification!.requestPermission();
  if (permission !== 'granted') return getPushState();

  const config = await serverConfig();
  const registration = await findRegistration();
  if (!config.enabled || !config.publicKey || !registration) return getPushState();

  const subscription =
    (await usableSubscription(registration, config.publicKey)) ??
    (await registration.pushManager.subscribe({
      userVisibleOnly: true,
      applicationServerKey: urlBase64ToUint8Array(config.publicKey),
    }));
  await syncSubscription(subscription);
  return 'subscribed';
}

export async function disablePush(): Promise<PushState> {
  if (Platform.OS !== 'web') return 'unsupported';
  await detachPush();
  return getPushState();
}

export async function detachPush(token?: string | null): Promise<void> {
  if (Platform.OS !== 'web') return;
  const subscription = await currentSubscription();
  if (!subscription) return;
  const { endpoint } = subscription;
  await apiRequest(SUBSCRIPTIONS, { method: 'DELETE', body: { endpoint }, token: token ?? undefined }).catch(() => {});
  await subscription.unsubscribe().catch(() => false);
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
