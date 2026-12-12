import { ApiError, apiRequest, authApi } from '@/lib/api';
import { catalogueApi } from '@/lib/catalogue';
import {
  deleteOfflineTutorial,
  listOfflineTutorials,
  OfflineQuotaError,
  putOfflineTutorial,
  type OfflineTutorial,
} from '@/lib/offline-db';

type SignedVideo = { url: string; expiresAt: string };

export class DownloadCancelled extends Error {
  constructor() {
    super('Téléchargement annulé');
    this.name = 'DownloadCancelled';
  }
}

export function formatBytes(bytes: number): string {
  if (bytes < 1024 * 1024) return `${Math.max(1, Math.round(bytes / 1024))} Ko`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} Mo`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} Go`;
}

async function storageEstimate(): Promise<{ usage: number; quota: number } | null> {
  try {
    const estimate = await globalThis.navigator?.storage?.estimate?.();
    if (estimate?.quota === undefined) return null;
    return { usage: estimate.usage ?? 0, quota: estimate.quota };
  } catch {
    return null;
  }
}

export async function readStorageUsage(records: OfflineTutorial[]) {
  const estimate = await storageEstimate();
  return {
    used: records.reduce((sum, record) => sum + record.size, 0),
    quota: estimate?.quota ?? null,
  };
}

async function fetchVideoBlob(url: string, signal: AbortSignal, onProgress: (ratio: number) => void) {
  let response: Response;
  try {
    response = await fetch(url, { signal });
  } catch {
    if (signal.aborted) throw new DownloadCancelled();
    throw new ApiError(0, 'Téléchargement impossible, vérifiez votre connexion');
  }
  if (!response.ok) throw new ApiError(response.status, 'Téléchargement impossible');

  const total = Number(response.headers.get('content-length')) || 0;
  const estimate = await storageEstimate();
  if (total && estimate && estimate.quota - estimate.usage < total) throw new OfflineQuotaError();

  const type = response.headers.get('content-type') || 'video/mp4';
  if (!response.body) {
    const blob = await response.blob();
    onProgress(1);
    return blob;
  }

  const reader = response.body.getReader();
  const chunks: Uint8Array[] = [];
  let received = 0;
  try {
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      chunks.push(value);
      received += value.length;
      if (total) onProgress(Math.min(1, received / total));
    }
  } catch {
    if (signal.aborted) throw new DownloadCancelled();
    throw new ApiError(0, 'Téléchargement interrompu');
  }
  onProgress(1);
  return new Blob(chunks as BlobPart[], { type });
}

export async function downloadTutorial(
  id: string,
  signal: AbortSignal,
  onProgress: (ratio: number) => void,
): Promise<OfflineTutorial> {
  const detail = await catalogueApi.tutorial(id);
  const signed = await apiRequest<SignedVideo>(`/v1/app/tutorials/${id}/download`);
  const video = await fetchVideoBlob(signed.url, signal, onProgress);
  if (signal.aborted) throw new DownloadCancelled();

  const record: OfflineTutorial = { id, detail, video, size: video.size, downloadedAt: Date.now() };
  await putOfflineTutorial(record);
  if (signal.aborted) {
    await deleteOfflineTutorial(id);
    throw new DownloadCancelled();
  }
  try {
    await globalThis.navigator?.storage?.persist?.();
  } catch {}
  return record;
}

export async function revalidateOfflineTutorials(): Promise<string[]> {
  const records = await listOfflineTutorials();
  if (records.length === 0) return [];

  try {
    const me = await authApi.me();
    if (!me.catalogueAccess.hasAccess) {
      await Promise.all(records.map((r) => deleteOfflineTutorial(r.id)));
      return records.map((r) => r.id);
    }
  } catch {
    return [];
  }

  const removed: string[] = [];
  for (const record of records) {
    try {
      await catalogueApi.tutorial(record.id);
    } catch (error) {
      if (error instanceof ApiError && (error.status === 403 || error.status === 404)) {
        await deleteOfflineTutorial(record.id);
        removed.push(record.id);
      }
    }
  }
  return removed;
}
