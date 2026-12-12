import 'fake-indexeddb/auto';

import { ApiError, apiRequest, authApi } from '@/lib/api';
import { catalogueApi, type TutorialDetail } from '@/lib/catalogue';
import {
  clearOfflineTutorials,
  getOfflineTutorial,
  listOfflineTutorials,
  OfflineQuotaError,
  putOfflineTutorial,
} from '@/lib/offline-db';
import { downloadTutorial, DownloadCancelled, revalidateOfflineTutorials } from '@/lib/offline-downloads';

jest.mock('react-native', () => ({ Platform: { OS: 'web' } }));
jest.mock('@/lib/api', () => ({
  ...jest.requireActual('@/lib/api'),
  apiRequest: jest.fn(),
  authApi: { me: jest.fn() },
}));
jest.mock('@/lib/catalogue', () => ({
  ...jest.requireActual('@/lib/catalogue'),
  catalogueApi: { tutorial: jest.fn() },
}));

const detail = { id: 1, title: 'Tuto', steps: [], materials: [] } as unknown as TutorialDetail;
const tutorialMock = catalogueApi.tutorial as jest.Mock;
const apiMock = apiRequest as jest.Mock;
const meMock = authApi.me as jest.Mock;

function record(id: string) {
  return { id, detail, video: new Blob(['video']), size: 5, downloadedAt: 1 };
}

function videoResponse(body: string) {
  const bytes = new TextEncoder().encode(body);
  return new Response(bytes, { headers: { 'content-length': String(bytes.length), 'content-type': 'video/mp4' } });
}

beforeEach(async () => {
  await clearOfflineTutorials();
  tutorialMock.mockReset().mockResolvedValue(detail);
  apiMock.mockReset().mockResolvedValue({ url: 'https://cdn.test/v.mp4', expiresAt: 'x' });
  meMock.mockReset();
  globalThis.fetch = jest.fn().mockResolvedValue(videoResponse('abcdef'));
});

describe('offline storage', () => {
  it('stores a tutorial with its video and detail, then frees the space on delete', async () => {
    const stored = await downloadTutorial('1', new AbortController().signal, () => {});
    expect(stored.size).toBe(6);
    const read = await getOfflineTutorial('1');
    expect(read?.detail.title).toBe('Tuto');
    expect(read?.video.size).toBe(6);

    const { deleteOfflineTutorial } = jest.requireActual('@/lib/offline-db');
    await deleteOfflineTutorial('1');
    expect(await listOfflineTutorials()).toEqual([]);
  });

  it('reports progress up to 100%', async () => {
    const seen: number[] = [];
    await downloadTutorial('1', new AbortController().signal, (p) => seen.push(p));
    expect(seen[seen.length - 1]).toBe(1);
  });

  it('writes nothing when the download is cancelled', async () => {
    const controller = new AbortController();
    (globalThis.fetch as jest.Mock).mockImplementation(async () => {
      controller.abort();
      return videoResponse('abcdef');
    });
    await expect(downloadTutorial('1', controller.signal, () => {})).rejects.toBeInstanceOf(DownloadCancelled);
    expect(await listOfflineTutorials()).toEqual([]);
  });

  it('refuses the download and writes nothing when the quota is too small', async () => {
    Object.defineProperty(globalThis, 'navigator', {
      configurable: true,
      value: { storage: { estimate: async () => ({ usage: 0, quota: 2 }) } },
    });
    await expect(downloadTutorial('1', new AbortController().signal, () => {})).rejects.toBeInstanceOf(
      OfflineQuotaError,
    );
    expect(await listOfflineTutorials()).toEqual([]);
    Object.defineProperty(globalThis, 'navigator', { configurable: true, value: undefined });
  });

  it('maps a QuotaExceededError during the write to a clear message and leaves nothing behind', async () => {
    const original = IDBObjectStore.prototype.put;
    IDBObjectStore.prototype.put = function () {
      throw new DOMException('full', 'QuotaExceededError');
    };
    try {
      await expect(putOfflineTutorial(record('2'))).rejects.toBeInstanceOf(OfflineQuotaError);
    } finally {
      IDBObjectStore.prototype.put = original;
    }
    expect(await listOfflineTutorials()).toEqual([]);
  });
});

describe('revalidation', () => {
  it('purges every local copy when catalogue access is gone', async () => {
    await putOfflineTutorial(record('1'));
    await putOfflineTutorial(record('2'));
    meMock.mockResolvedValue({ catalogueAccess: { hasAccess: false } });
    expect((await revalidateOfflineTutorials()).sort()).toEqual(['1', '2']);
    expect(await listOfflineTutorials()).toEqual([]);
  });

  it('removes only the tutorials the server now refuses', async () => {
    await putOfflineTutorial(record('1'));
    await putOfflineTutorial(record('2'));
    meMock.mockResolvedValue({ catalogueAccess: { hasAccess: true } });
    tutorialMock.mockImplementation(async (id: string) => {
      if (id === '2') throw new ApiError(403, 'no');
      return detail;
    });
    expect(await revalidateOfflineTutorials()).toEqual(['2']);
    expect((await listOfflineTutorials()).map((r) => r.id)).toEqual(['1']);
  });

  it('keeps everything when the check cannot reach the server', async () => {
    await putOfflineTutorial(record('1'));
    meMock.mockRejectedValue(new ApiError(0, 'offline'));
    expect(await revalidateOfflineTutorials()).toEqual([]);
    expect(await listOfflineTutorials()).toHaveLength(1);
  });
});
