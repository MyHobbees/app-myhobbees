import { useAuthStore, type AuthUser } from '@/stores/use-auth-store';

const API_URL = (process.env.EXPO_PUBLIC_API_URL ?? 'http://localhost:8080').replace(/\/+$/, '');

export class ApiError extends Error {
  status: number;

  constructor(status: number, message: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
  }
}

type RequestOptions = {
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';
  body?: unknown;
  token?: string;
};

async function readError(response: Response): Promise<string> {
  try {
    const data = await response.json();
    if (data && typeof data.error === 'string') return data.error;
  } catch {}
  return `Erreur ${response.status}`;
}

export async function apiRequest<T>(path: string, { method = 'GET', body, token: tokenOverride }: RequestOptions = {}): Promise<T> {
  const token = tokenOverride ?? useAuthStore.getState().token;
  const headers: Record<string, string> = { Accept: 'application/json' };
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  if (token) headers.Authorization = `Bearer ${token}`;

  let response: Response;
  try {
    response = await fetch(`${API_URL}${path}`, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, 'Connexion au serveur impossible');
  }

  if (!response.ok) {
    if (response.status === 401 && token && useAuthStore.getState().token === token) {
      useAuthStore.getState().logout();
    }
    throw new ApiError(response.status, await readError(response));
  }

  if (response.status === 204) return undefined as T;
  return (await response.json()) as T;
}

export type LoginResponse = { token: string; user: AuthUser };

export type CatalogueAccess = {
  hasAccess: boolean;
  accessUntil: string | null;
  reason: 'subscription' | 'one_off' | 'none';
};

export type MeResponse = { userId: number; email: string; catalogueAccess: CatalogueAccess };

export const authApi = {
  login: (email: string, password: string) =>
    apiRequest<LoginResponse>('/v1/app/auth/login', { method: 'POST', body: { email, password } }),
  activate: (token: string, password: string) =>
    apiRequest<{ ok: boolean }>('/v1/app/auth/activate', { method: 'POST', body: { token, password } }),
  requestPasswordReset: (email: string) =>
    apiRequest<{ message: string }>('/v1/app/auth/password-reset/request', { method: 'POST', body: { email } }),
  confirmPasswordReset: (token: string, password: string) =>
    apiRequest<{ ok: boolean }>('/v1/app/auth/password-reset/confirm', {
      method: 'POST',
      body: { token, password },
    }),
  me: () => apiRequest<MeResponse>('/v1/app/me'),
};

export type AppProfile = {
  id: string;
  email: string;
  displayName: string;
  username: string;
  avatarKey: string | null;
  avatarUrl: string;
};

export type AvatarUpload = { key: string; url: string; readUrl?: string; contentType: string };

export const profileApi = {
  get: () => apiRequest<AppProfile>('/v1/app/me/profile'),
  update: (displayName: string, username: string) =>
    apiRequest<AppProfile>('/v1/app/me', { method: 'PATCH', body: { displayName, username } }),
  presignAvatar: (contentType: string, size: number) =>
    apiRequest<AvatarUpload>('/v1/app/me/avatar', { method: 'POST', body: { contentType, size } }),
  completeAvatar: (key: string) =>
    apiRequest<AppProfile>('/v1/app/me/avatar/complete', { method: 'PUT', body: { key } }),
};

export async function uploadAvatar(uri: string, contentType: string): Promise<AppProfile> {
  const blob = await (await fetch(uri)).blob();
  const upload = await profileApi.presignAvatar(contentType, blob.size);
  let response: Response;
  try {
    response = await fetch(upload.url, { method: 'PUT', headers: { 'Content-Type': contentType }, body: blob });
  } catch {
    throw new ApiError(0, "Envoi de l'image impossible");
  }
  if (!response.ok) throw new ApiError(response.status, "Envoi de l'image impossible");
  return profileApi.completeAvatar(upload.key);
}
