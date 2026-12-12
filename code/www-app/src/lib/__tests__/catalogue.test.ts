import { findBoxPlan, formatDuration, matchesSearch, tutorialStatusLabel, tutorialsOfBox, type CatalogueResponse } from '@/lib/catalogue';
import { themeById } from '@/lib/theme-style';

jest.mock('react-native', () => ({ Platform: { OS: 'web' } }));

describe('themeById', () => {
  it('matches a known theme by id or accented name', () => {
    expect(themeById('macrame').emoji).toBe('🪢');
    expect(themeById('Macramé').id).toBe('macrame');
    expect(themeById('Peinture par numéros').id).toBe('peinture');
  });

  it('falls back to a generic style for an unknown theme', () => {
    const style = themeById('Poterie');
    expect(style.name).toBe('Poterie');
    expect(style.emoji).toBe('🐝');
  });
});

describe('catalogue helpers', () => {
  const tutorial = { description: null, xp: 10, status: 'not_started' as const, position: 1 };
  const data: CatalogueResponse = {
    locked: false,
    themes: [{ theme: 'crochet' }],
    boxPlans: [{ id: 1, theme: 'crochet', level: 1, slug: 'c1', name: 'Abeille', description: null, myRating: null }],
    tutorials: [
      { ...tutorial, id: 10, boxPlanId: 1, title: 'A', slug: 'a', durationSec: 90, stepsCount: 2 },
      { ...tutorial, id: 11, boxPlanId: 2, title: 'B', slug: 'b', durationSec: null, stepsCount: 0 },
    ],
  };

  it('finds a box plan from a route param', () => {
    expect(findBoxPlan(data, '1')?.name).toBe('Abeille');
    expect(findBoxPlan(data, '9')).toBeUndefined();
    expect(findBoxPlan(null, '1')).toBeUndefined();
  });

  it('keeps only the tutorials of a box', () => {
    expect(tutorialsOfBox(data, 1).map((t) => t.id)).toEqual([10]);
    expect(tutorialsOfBox(null, 1)).toEqual([]);
  });

  it('formats durations', () => {
    expect(formatDuration(90)).toBe('2 min');
    expect(formatDuration(10)).toBe('1 min');
    expect(formatDuration(null)).toBeNull();
  });

  it('searches titles and descriptions without accents or case', () => {
    const tutorial = { title: 'Le nœud plat', description: 'Macramé facile' };
    expect(matchesSearch(tutorial, '  MACRAME ')).toBe(true);
    expect(matchesSearch(tutorial, 'plat')).toBe(true);
    expect(matchesSearch(tutorial, 'bougie')).toBe(false);
    expect(matchesSearch(tutorial, '')).toBe(true);
  });

  it('labels the tutorial status', () => {
    expect(tutorialStatusLabel('not_started', 0, 6)).toBeNull();
    expect(tutorialStatusLabel('in_progress', 5, 6)).toBe('En cours · étape 6/6');
    expect(tutorialStatusLabel('in_progress', 0, 0)).toBe('En cours');
    expect(tutorialStatusLabel('not_started', 6, 6)).toBe('Terminé');
    expect(tutorialStatusLabel('completed', 0, 6)).toBe('Terminé');
  });
});
