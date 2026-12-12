import {
  accentKeyFor,
  filterNotifications,
  groupNotifications,
  notificationCategory,
  pluralize,
  ratingWord,
  sectionKeyFor,
  tagToneFor,
  whenLabel,
} from '@/lib/community';
import type { AppNotification, NotificationType } from '@/lib/notifications-api';

const NOW = new Date(2026, 11, 12, 15, 0, 0).getTime();

function at(daysAgo: number, hour = 9) {
  const date = new Date(NOW);
  date.setDate(date.getDate() - daysAgo);
  date.setHours(hour, 0, 0, 0);
  return date.toISOString();
}

function notification(id: number, type: NotificationType, createdAt: string): AppNotification {
  return { id, type, title: `n${id}`, body: '', link: null, count: 1, readAt: null, createdAt };
}

describe('sectionKeyFor', () => {
  it('buckets by calendar day then by the last week', () => {
    expect(sectionKeyFor(at(0, 1), NOW)).toBe('today');
    expect(sectionKeyFor(at(1, 23), NOW)).toBe('week');
    expect(sectionKeyFor(at(6), NOW)).toBe('week');
    expect(sectionKeyFor(at(7), NOW)).toBe('earlier');
  });
});

describe('groupNotifications', () => {
  it('keeps order, drops empty sections and labels them', () => {
    const items = [
      notification(1, 'shipment', at(0, 2)),
      notification(2, 'forum_like', at(2)),
      notification(3, 'badge', at(3)),
      notification(4, 'reminder', at(20)),
    ];
    const sections = groupNotifications(items, NOW);
    expect(sections.map((s) => [s.key, s.label, s.items.map((n) => n.id)])).toEqual([
      ['today', 'Aujourd’hui', [1]],
      ['week', 'Cette semaine', [2, 3]],
      ['earlier', 'Plus ancien', [4]],
    ]);
  });

  it('returns nothing for an empty list', () => {
    expect(groupNotifications([], NOW)).toEqual([]);
  });
});

describe('notification categories', () => {
  it('maps types to the three user facing categories', () => {
    expect(notificationCategory('shipment')).toBe('box');
    expect(notificationCategory('forum_reply')).toBe('community');
    expect(notificationCategory('forum_like')).toBe('community');
    expect(notificationCategory('badge')).toBe('reminders');
    expect(notificationCategory('rating_reminder')).toBe('reminders');
  });

  it('filters by category and keeps everything for all', () => {
    const items = [
      notification(1, 'shipment', at(0)),
      notification(2, 'forum_reply', at(0)),
      notification(3, 'reminder', at(0)),
    ];
    expect(filterNotifications(items, 'all')).toHaveLength(3);
    expect(filterNotifications(items, 'community').map((n) => n.id)).toEqual([2]);
  });
});

describe('whenLabel', () => {
  it('uses relative time within a day and the weekday within a week', () => {
    expect(whenLabel(new Date(NOW - 10 * 60_000).toISOString(), NOW)).toBe('il y a 10 min');
    expect(whenLabel(at(3), NOW)).toBe(
      new Date(at(3)).toLocaleDateString('fr-FR', { weekday: 'long' }),
    );
    expect(whenLabel(at(30), NOW)).toBe(
      new Date(at(30)).toLocaleDateString('fr-FR', { day: 'numeric', month: 'short' }),
    );
  });
});

describe('avatar and tag colours', () => {
  it('is deterministic', () => {
    expect(accentKeyFor('camille')).toBe(accentKeyFor('camille'));
    expect(tagToneFor('aquarelle')).toBe(tagToneFor('aquarelle'));
    expect(['pink', 'blue', 'yellow', 'green']).toContain(accentKeyFor(null));
  });
});

describe('tag tones', () => {
  it('follows the box theme tone', () => {
    expect(tagToneFor('aquarelle')).toBe('pink');
    expect(tagToneFor('macrame')).toBe('blue');
    expect(tagToneFor('broderie')).toBe('yellow');
    expect(tagToneFor('bougies')).toBe('green');
    expect(tagToneFor(null)).toBe('yellow');
  });
});

describe('labels', () => {
  it('words the rating and pluralizes', () => {
    expect(ratingWord(0)).toBe('');
    expect(ratingWord(5)).toBe('Coup de cœur !');
    expect(pluralize(1, 'réponse')).toBe('1 réponse');
    expect(pluralize(8, 'réponse')).toBe('8 réponses');
    expect(pluralize(0, 'réponse')).toBe('0 réponse');
  });
});
