const CACHE = 'myhobbees-shell-v1';
const SHELL_URL = '/';

async function precacheShell() {
  const cache = await caches.open(CACHE);
  const response = await fetch(SHELL_URL, { cache: 'reload' });
  const html = await response.clone().text();
  await cache.put(SHELL_URL, response);
  const assets = new Set();
  for (const match of html.matchAll(/(?:src|href)="(\/[^"]+\.(?:js|css|ico|png|svg|woff2?|ttf))"/g)) {
    assets.add(match[1]);
  }
  await Promise.all(
    [...assets].map(async (asset) => {
      try {
        await cache.add(asset);
      } catch {}
    }),
  );
}

self.addEventListener('install', (event) => {
  event.waitUntil(precacheShell().then(() => self.skipWaiting()));
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) => Promise.all(keys.filter((key) => key !== CACHE).map((key) => caches.delete(key))))
      .then(() => self.clients.claim()),
  );
});

async function navigate(request) {
  const cache = await caches.open(CACHE);
  try {
    const response = await fetch(request);
    if (response.ok) cache.put(request, response.clone());
    return response;
  } catch {
    return (await cache.match(request)) ?? (await cache.match(SHELL_URL)) ?? Response.error();
  }
}

async function staleWhileRevalidate(request) {
  const cache = await caches.open(CACHE);
  const cached = await cache.match(request);
  const network = fetch(request)
    .then((response) => {
      if (response.ok) cache.put(request, response.clone());
      return response;
    })
    .catch(() => null);
  return cached ?? (await network) ?? Response.error();
}

self.addEventListener('fetch', (event) => {
  const { request } = event;
  if (request.method !== 'GET') return;
  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return;
  if (request.headers.has('range')) return;

  if (request.mode === 'navigate') {
    event.respondWith(navigate(request));
    return;
  }
  event.respondWith(staleWhileRevalidate(request));
});

self.addEventListener('push', (event) => {
  let data = {};
  try {
    data = event.data ? event.data.json() : {};
  } catch {}
  const title = typeof data.title === 'string' && data.title ? data.title : 'MyHobbees';
  event.waitUntil(
    self.registration.showNotification(title, {
      body: typeof data.body === 'string' ? data.body : '',
      tag: typeof data.tag === 'string' ? data.tag : undefined,
      data: { link: typeof data.link === 'string' ? data.link : '' },
    }),
  );
});

self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  const link = event.notification.data && event.notification.data.link;
  event.waitUntil(openLink(link));
});

async function openLink(link) {
  let target = new URL('/notifications', self.location.origin);
  try {
    const url = new URL(link || '', self.location.origin);
    if (link && url.protocol === 'https:') target = url;
  } catch {}
  if (target.origin === self.location.origin) {
    const windows = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
    for (const client of windows) {
      if (new URL(client.url).origin !== target.origin) continue;
      try {
        await client.focus();
        if (client.url === target.href) return undefined;
        await client.navigate(target.href);
        return undefined;
      } catch {
        break;
      }
    }
  }
  return self.clients.openWindow(target.href);
}
