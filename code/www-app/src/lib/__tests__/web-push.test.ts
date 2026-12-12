import {
  canOfferPush,
  isIosDevice,
  resolvePushState,
  urlBase64ToUint8Array,
  sameApplicationServerKey,
  type PushEnvironment,
} from '@/lib/web-push';

jest.mock('react-native', () => ({ Platform: { OS: 'web' } }));
jest.mock('@/lib/api', () => ({ apiRequest: jest.fn() }));

const base: PushEnvironment = {
  web: true,
  ios: false,
  standalone: false,
  apiSupported: true,
  permission: 'default',
  subscribed: false,
};

describe('urlBase64ToUint8Array', () => {
  it('decodes a url-safe base64 key without padding', () => {
    expect(Array.from(urlBase64ToUint8Array('AQID_w'))).toEqual([1, 2, 3, 255]);
  });

  it('decodes a 65-byte VAPID key', () => {
    const key = btoa(String.fromCharCode(...new Array(65).fill(4))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
    expect(urlBase64ToUint8Array(key)).toHaveLength(65);
  });
});

describe('isIosDevice', () => {
  it('detects iPhone, iPad and desktop-class iPadOS', () => {
    expect(isIosDevice('Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X)')).toBe(true);
    expect(isIosDevice('Mozilla/5.0 (iPad; CPU OS 17_0 like Mac OS X)')).toBe(true);
    expect(isIosDevice('Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)', 5)).toBe(true);
  });

  it('does not flag desktop or Android', () => {
    expect(isIosDevice('Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)', 0)).toBe(false);
    expect(isIosDevice('Mozilla/5.0 (Linux; Android 14)')).toBe(false);
  });
});

describe('resolvePushState', () => {
  it('is unsupported off the web, native stays untouched', () => {
    expect(resolvePushState({ ...base, web: false }, true)).toBe('unsupported');
  });

  it('asks iOS Safari tabs to install the app first, even without push API', () => {
    expect(resolvePushState({ ...base, ios: true, apiSupported: false }, true)).toBe('install-required');
  });

  it('reports disabled before asking iOS users to install', () => {
    expect(resolvePushState({ ...base, ios: true }, false)).toBe('disabled');
  });

  it('allows an installed iOS app', () => {
    expect(resolvePushState({ ...base, ios: true, standalone: true }, true)).toBe('idle');
  });

  it('reports missing browser support and a server without VAPID keys', () => {
    expect(resolvePushState({ ...base, apiSupported: false }, true)).toBe('unsupported');
    expect(resolvePushState(base, false)).toBe('disabled');
  });

  it('maps permission and subscription', () => {
    expect(resolvePushState({ ...base, permission: 'denied' }, true)).toBe('denied');
    expect(resolvePushState({ ...base, permission: 'granted' }, true)).toBe('idle');
    expect(resolvePushState({ ...base, permission: 'granted', subscribed: true }, true)).toBe('subscribed');
  });
});

describe('canOfferPush', () => {
  it('never offers before a first useful action', () => {
    expect(canOfferPush('idle', false, false)).toBe(false);
  });

  it('offers once, then respects the dismissal', () => {
    expect(canOfferPush('idle', true, false)).toBe(true);
    expect(canOfferPush('install-required', true, false)).toBe(true);
    expect(canOfferPush('idle', true, true)).toBe(false);
  });

  it('stays silent when push cannot work or is already on', () => {
    for (const state of ['unsupported', 'disabled', 'denied', 'subscribed'] as const) {
      expect(canOfferPush(state, true, false)).toBe(false);
    }
  });
});

describe('sameApplicationServerKey', () => {
  const key = 'AQID_w';

  it('matches identical keys and rejects rotated or missing ones', () => {
    expect(sameApplicationServerKey(new Uint8Array([1, 2, 3, 255]).buffer, key)).toBe(true);
    expect(sameApplicationServerKey(new Uint8Array([1, 2, 3, 254]).buffer, key)).toBe(false);
    expect(sameApplicationServerKey(new Uint8Array([1, 2, 3]).buffer, key)).toBe(false);
    expect(sameApplicationServerKey(null, key)).toBe(false);
  });
});
