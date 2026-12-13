#!/usr/bin/env node
// Captures the www-app screens at the two mockup widths (390 px mobile, 1440 px desktop),
// named like the reference screenshots in aidd_docs/design/app/screenshots, so each capture
// can be compared with its mockup. See aidd_docs/design/app/README.md.
//
// Usage (the web app must be running, e.g. `npm run web`):
//   MH_EMAIL=... MH_PASSWORD=... node scripts/capture-screens.mjs [Artboard ...]
// Env:
//   APP_URL       web app origin (default http://localhost:8081)
//   API_URL       API origin (default EXPO_PUBLIC_API_URL, else http://localhost:8080)
//   MH_EMAIL / MH_PASSWORD   an active app account that has catalogue access and some content
//   TUTORIAL_ID / TOPIC_ID   force the ids used for the detail screens
//   OUT_DIR       output folder (default .screens, git-ignored)
// Playwright is not a dependency of www-app: the script uses the copy installed on the machine
// (`npm i -g playwright` or `npx playwright install chromium` if it is missing).

import { createRequire } from 'node:module';
import { mkdir } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const require = createRequire(import.meta.url);
let chromium;
try {
  ({ chromium } = require('playwright'));
} catch {
  try {
    ({ chromium } = await import('playwright'));
  } catch {
    console.error('playwright not found: install it globally (npm i -g playwright) and run again');
    process.exit(1);
  }
}

const APP_URL = (process.env.APP_URL ?? 'http://localhost:8081').replace(/\/+$/, '');
const API_URL = (process.env.API_URL ?? process.env.EXPO_PUBLIC_API_URL ?? 'http://localhost:8080').replace(/\/+$/, '');
const OUT_DIR = path.resolve(process.env.OUT_DIR ?? '.screens');
const { MH_EMAIL, MH_PASSWORD } = process.env;

if (!MH_EMAIL || !MH_PASSWORD) {
  console.error('set MH_EMAIL and MH_PASSWORD (an active app account)');
  process.exit(1);
}

async function api(pathname, { token, method = 'GET', body } = {}) {
  const res = await fetch(`${API_URL}${pathname}`, {
    method,
    headers: {
      Accept: 'application/json',
      ...(body ? { 'Content-Type': 'application/json' } : {}),
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  });
  if (!res.ok) throw new Error(`${method} ${pathname}: ${res.status}`);
  return res.json();
}

const login = await api('/v1/app/auth/login', { method: 'POST', body: { email: MH_EMAIL, password: MH_PASSWORD } });
const token = login.token;

const catalogue = await api('/v1/app/catalogue', { token }).catch(() => null);
const topics = await api('/v1/app/forum/topics', { token }).catch(() => null);
const tutorialId = process.env.TUTORIAL_ID ?? catalogue?.tutorials?.[0]?.id;
const topicId = process.env.TOPIC_ID ?? topics?.items?.[0]?.id;

// Artboard name (= reference screenshot name) -> route. Mobile artboards are captured at
// 390x844, Web-* artboards at 1440x1000. Evaluation screens (rating sheet after the final step)
// need a tutorial completion and are not reachable by URL: compare them by hand.
const MOBILE = { width: 390, height: 844 };
const DESKTOP = { width: 1440, height: 1000 };
const screens = [
  ['Main', '/', MOBILE],
  ['Catalogue', '/tutos', MOBILE],
  ['Lecteur', tutorialId && `/tutorial/${tutorialId}`, MOBILE],
  ['Telechargements', '/telechargements', MOBILE],
  ['Communaute', '/communaute', MOBILE],
  ['Sujet', topicId && `/community/topic/${topicId}`, MOBILE],
  ['NouveauSujet', '/community/new', MOBILE],
  ['Profil', '/profil', MOBILE],
  ['Notifications', '/notifications', MOBILE],
  ['Web-Accueil', '/', DESKTOP],
  ['Web-Catalogue', '/tutos', DESKTOP],
  ['Web-Lecteur', tutorialId && `/tutorial/${tutorialId}`, DESKTOP],
  ['Web-Ruche', '/communaute', DESKTOP],
  ['Web-NouveauSujet', '/community/new', DESKTOP],
  ['Web-Profil', '/profil', DESKTOP],
  ['Web-Notifications', '/notifications', DESKTOP],
];

const only = new Set(process.argv.slice(2));
// The API only answers CORS preflights itself; on stg/prd API Gateway adds the CORS headers.
// Locally nothing does, so a local capture turns the browser's same-origin check off.
const local = /^https?:\/\/(localhost|127\.0\.0\.1)(:\d+)?$/.test(API_URL);
const browser = await chromium.launch({ args: local ? ['--disable-web-security'] : [] });
const results = [];
try {
  for (const [name, route, viewport] of screens) {
    if (only.size && !only.has(name)) continue;
    if (!route) {
      results.push([name, 'skipped: no id found (set TUTORIAL_ID / TOPIC_ID)']);
      continue;
    }
    const context = await browser.newContext({ viewport, deviceScaleFactor: 1 });
    await context.addInitScript(
      ([state]) => localStorage.setItem('app-auth', state),
      [JSON.stringify({ state: { token, user: login.user }, version: 1 })],
    );
    const page = await context.newPage();
    const errors = [];
    page.on('pageerror', (e) => errors.push(e.message));
    await page.goto(`${APP_URL}${route}`, { waitUntil: 'networkidle' }).catch(() => {});
    // the first request of a dev server can still be bundling: wait for text before the shot
    await page.waitForFunction(() => document.body.innerText.trim().length > 0, null, { timeout: 30000 }).catch(() => {});
    await page.waitForTimeout(1500);
    const folder = path.join(OUT_DIR, viewport === DESKTOP ? 'desktop' : 'mobile');
    await mkdir(folder, { recursive: true });
    const file = path.join(folder, `${name}.png`);
    await page.screenshot({ path: file, fullPage: name === 'Profil' });
    results.push([name, `${path.relative(process.cwd(), file)}${errors.length ? `  (page errors: ${errors.length})` : ''}`]);
    await context.close();
  }
} finally {
  await browser.close();
}

const ref = path.relative(process.cwd(), path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../aidd_docs/design/app/screenshots'));
console.log(`references: ${ref}/{mobile,desktop}/<name>.png`);
for (const [name, outcome] of results) console.log(`${name.padEnd(18)} ${outcome}`);
