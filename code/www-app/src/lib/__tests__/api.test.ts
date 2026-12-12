import { ApiError, apiRequest, authApi } from '@/lib/api';
import { useAuthStore } from '@/stores/use-auth-store';

jest.mock('react-native', () => ({ Platform: { OS: 'web' } }));

const user = { id: 1, email: 'a@b.fr', displayName: null, username: null, avatarKey: null };

function mockFetch(status: number, body?: unknown) {
  const fn = jest.fn().mockResolvedValue({
    ok: status >= 200 && status < 300,
    status,
    json: async () => {
      if (body === undefined) throw new Error('no body');
      return body;
    },
  });
  (globalThis as unknown as { fetch: unknown }).fetch = fn;
  return fn;
}

beforeEach(() => {
  useAuthStore.setState({ token: null, user: null });
});

describe('apiRequest', () => {
  it('sends the bearer token and JSON body', async () => {
    useAuthStore.setState({ token: 'tok', user });
    const fetchMock = mockFetch(200, { ok: true });
    await apiRequest('/v1/app/me');
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe('http://localhost:8080/v1/app/me');
    expect(init.headers.Authorization).toBe('Bearer tok');
  });

  it('sends no Authorization header without a session', async () => {
    const fetchMock = mockFetch(200, { token: 't', user });
    await authApi.login('a@b.fr', 'secret');
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe('http://localhost:8080/v1/app/auth/login');
    expect(init.method).toBe('POST');
    expect(init.headers.Authorization).toBeUndefined();
    expect(JSON.parse(init.body)).toEqual({ email: 'a@b.fr', password: 'secret' });
  });

  it('logs out on 401 when a token was sent', async () => {
    useAuthStore.setState({ token: 'tok', user });
    mockFetch(401, { error: 'Unauthorized' });
    await expect(apiRequest('/v1/app/me')).rejects.toMatchObject({ status: 401, message: 'Unauthorized' });
    expect(useAuthStore.getState().token).toBeNull();
  });

  it('does not touch the session on 401 without a token', async () => {
    mockFetch(401, { error: 'Invalid credentials' });
    await expect(authApi.login('a@b.fr', 'x')).rejects.toBeInstanceOf(ApiError);
  });

  it('keeps a newer session when a stale request gets 401', async () => {
    useAuthStore.setState({ token: 'old', user });
    const fn = mockFetch(401, { error: 'Unauthorized' });
    fn.mockImplementationOnce(async () => {
      useAuthStore.setState({ token: 'new', user });
      return { ok: false, status: 401, json: async () => ({ error: 'Unauthorized' }) };
    });
    await expect(apiRequest('/v1/app/me')).rejects.toBeInstanceOf(ApiError);
    expect(useAuthStore.getState().token).toBe('new');
  });

  it('falls back to a generic message when the error body is not JSON', async () => {
    mockFetch(500);
    await expect(apiRequest('/x')).rejects.toMatchObject({ status: 500, message: 'Erreur 500' });
  });

  it('maps network failures to status 0', async () => {
    (globalThis as unknown as { fetch: unknown }).fetch = jest.fn().mockRejectedValue(new Error('down'));
    await expect(apiRequest('/x')).rejects.toMatchObject({ status: 0 });
  });
});
