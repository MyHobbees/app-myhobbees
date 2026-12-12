import type { TutorialDetail } from '@/lib/catalogue';

const DB_NAME = 'myhobbees-offline';
const STORE = 'tutorials';

export type OfflineTutorial = {
  id: string;
  detail: TutorialDetail;
  video: Blob;
  size: number;
  downloadedAt: number;
};

export class OfflineQuotaError extends Error {
  constructor() {
    super('Espace de stockage insuffisant sur cet appareil. Libérez de la place ou supprimez un téléchargement.');
    this.name = 'OfflineQuotaError';
  }
}

export function offlineSupported(): boolean {
  return typeof globalThis.indexedDB !== 'undefined';
}

function open(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = globalThis.indexedDB.open(DB_NAME, 1);
    request.onupgradeneeded = () => request.result.createObjectStore(STORE, { keyPath: 'id' });
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
  });
}

async function run<T>(mode: IDBTransactionMode, action: (store: IDBObjectStore) => IDBRequest<T>): Promise<T> {
  const db = await open();
  try {
    return await new Promise<T>((resolve, reject) => {
      const tx = db.transaction(STORE, mode);
      const request = action(tx.objectStore(STORE));
      let result: T;
      request.onsuccess = () => {
        result = request.result;
      };
      tx.oncomplete = () => resolve(result);
      tx.onabort = () => reject(tx.error ?? request.error ?? new DOMException('aborted', 'QuotaExceededError'));
      tx.onerror = () => reject(tx.error ?? request.error);
    });
  } finally {
    db.close();
  }
}

function isQuotaError(error: unknown): boolean {
  return typeof error === 'object' && error !== null && (error as { name?: string }).name === 'QuotaExceededError';
}

export async function putOfflineTutorial(record: OfflineTutorial): Promise<void> {
  try {
    await run('readwrite', (store) => store.put(record));
  } catch (error) {
    if (isQuotaError(error)) throw new OfflineQuotaError();
    throw error;
  }
}

export function getOfflineTutorial(id: string): Promise<OfflineTutorial | undefined> {
  return run('readonly', (store) => store.get(id));
}

export function listOfflineTutorials(): Promise<OfflineTutorial[]> {
  return run('readonly', (store) => store.getAll());
}

export async function deleteOfflineTutorial(id: string): Promise<void> {
  await run('readwrite', (store) => store.delete(id));
}

export async function clearOfflineTutorials(): Promise<void> {
  await run('readwrite', (store) => store.clear());
}
