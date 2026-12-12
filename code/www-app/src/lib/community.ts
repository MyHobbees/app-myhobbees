import type { ToneName } from '@/constants/theme';
import type { AppNotification, NotificationType } from '@/lib/notifications-api';
import { themeById } from '@/lib/theme-style';
import { timeAgo } from '@/lib/utils';

export type AccentKey = 'pink' | 'blue' | 'yellow' | 'green';
export type TagTone = ToneName;

const ACCENTS: AccentKey[] = ['pink', 'blue', 'yellow', 'green'];

function hashOf(seed: string): number {
  let hash = 0;
  for (let i = 0; i < seed.length; i++) hash = (hash * 31 + seed.charCodeAt(i)) >>> 0;
  return hash;
}

export function accentKeyFor(seed: string | null | undefined): AccentKey {
  return ACCENTS[hashOf(seed ?? '') % ACCENTS.length];
}

export function tagToneFor(theme: string | null | undefined): TagTone {
  return themeById(theme ?? '').tone;
}

export function tagLabel(name: string): string {
  return `#${name}`;
}

export type NotificationCategory = 'box' | 'community' | 'reminders';
export type NotificationFilter = 'all' | NotificationCategory;

export const notificationFilters: { id: NotificationFilter; label: string }[] = [
  { id: 'all', label: 'Toutes' },
  { id: 'box', label: 'Mes box' },
  { id: 'community', label: 'La ruche' },
  { id: 'reminders', label: 'Rappels' },
];

const CATEGORY_OF: Record<NotificationType, NotificationCategory> = {
  shipment: 'box',
  forum_reply: 'community',
  forum_like: 'community',
  moderation: 'community',
  reminder: 'reminders',
  rating_reminder: 'reminders',
  badge: 'reminders',
};

export function notificationCategory(type: NotificationType): NotificationCategory {
  return CATEGORY_OF[type] ?? 'reminders';
}

export function categoryLabel(category: NotificationCategory): string {
  return notificationFilters.find((filter) => filter.id === category)?.label ?? '';
}

export function filterNotifications(items: AppNotification[], filter: NotificationFilter): AppNotification[] {
  if (filter === 'all') return items;
  return items.filter((item) => notificationCategory(item.type) === filter);
}

export type NotificationSectionKey = 'today' | 'week' | 'earlier';

export type NotificationSection = {
  key: NotificationSectionKey;
  label: string;
  items: AppNotification[];
};

const SECTION_LABELS: Record<NotificationSectionKey, string> = {
  today: 'Aujourd’hui',
  week: 'Cette semaine',
  earlier: 'Plus ancien',
};

const DAY_MS = 86_400_000;

function startOfDay(timestamp: number): number {
  const date = new Date(timestamp);
  date.setHours(0, 0, 0, 0);
  return date.getTime();
}

export function sectionKeyFor(iso: string, now: number): NotificationSectionKey {
  const created = new Date(iso).getTime();
  const today = startOfDay(now);
  if (created >= today) return 'today';
  if (created >= today - 6 * DAY_MS) return 'week';
  return 'earlier';
}

export function groupNotifications(items: AppNotification[], now: number): NotificationSection[] {
  const buckets: Record<NotificationSectionKey, AppNotification[]> = { today: [], week: [], earlier: [] };
  for (const item of items) buckets[sectionKeyFor(item.createdAt, now)].push(item);
  return (['today', 'week', 'earlier'] as const)
    .filter((key) => buckets[key].length > 0)
    .map((key) => ({ key, label: SECTION_LABELS[key], items: buckets[key] }));
}

export function whenLabel(iso: string, now: number): string {
  if (now - new Date(iso).getTime() < DAY_MS) return timeAgo(iso, now);
  const date = new Date(iso);
  if (sectionKeyFor(iso, now) === 'week') return date.toLocaleDateString('fr-FR', { weekday: 'long' });
  return date.toLocaleDateString('fr-FR', { day: 'numeric', month: 'short' });
}

const RATING_WORDS = ['', 'Bof', 'Moyen', 'Bien', 'Très bien !', 'Coup de cœur !'];

export function ratingWord(stars: number): string {
  return RATING_WORDS[stars] ?? '';
}

export function pluralize(count: number, singular: string, plural = `${singular}s`): string {
  return `${count} ${count > 1 ? plural : singular}`;
}
