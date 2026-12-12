import { ApiError } from '@/lib/api';
import {
  difficultyToLevel,
  levelToDifficulty,
  nextBoxErrorMessage,
  selectorState,
} from '@/lib/difficulty';
import type { NextShipment } from '@/lib/shipments';

jest.mock('react-native', () => ({ Platform: { OS: 'web' } }));

const next: NextShipment = {
  date: '2026-07-20T00:00:00Z',
  box: { name: 'Box Crochet', theme: 'crochet', level: 2 },
  changeDeadline: '2026-07-13T00:00:00Z',
  canChange: true,
};
const before = new Date('2026-07-01T00:00:00Z').getTime();
const after = new Date('2026-07-15T00:00:00Z').getTime();

describe('difficulty levels', () => {
  it('maps API levels 1..3 to difficulties and back', () => {
    expect(levelToDifficulty(1)).toBe('decouverte');
    expect(levelToDifficulty(2)).toBe('niveau1');
    expect(levelToDifficulty(3)).toBe('approfondissement');
    expect(levelToDifficulty(0)).toBeNull();
    expect(levelToDifficulty(4)).toBeNull();
    expect(levelToDifficulty(null)).toBeNull();
    expect(difficultyToLevel('approfondissement')).toBe(3);
  });
});

describe('selectorState', () => {
  it('is unavailable without a next shipment', () => {
    expect(selectorState(null, before).kind).toBe('unavailable');
  });

  it('is open and selects the next box level before the deadline', () => {
    const state = selectorState(next, before);
    expect(state).toMatchObject({ kind: 'open', selected: 'niveau1' });
    expect(state.message).toContain('13 juillet');
  });

  it('is locked once the deadline passed', () => {
    const state = selectorState({ ...next, canChange: false }, after);
    expect(state).toMatchObject({ kind: 'locked', selected: 'niveau1' });
    expect(state.message).toContain('20 juillet');
  });

  it('is locked with a generic message when the API refuses before the deadline', () => {
    const state = selectorState({ ...next, canChange: false }, before);
    expect(state.kind).toBe('locked');
    expect(state.message).toContain('pas disponible');
  });

  it('selects nothing when the next box is unknown', () => {
    expect(selectorState({ ...next, box: null }, before)).toMatchObject({ kind: 'open', selected: null });
  });
});

describe('nextBoxErrorMessage', () => {
  it('explains deadline and missing subscription errors', () => {
    expect(nextBoxErrorMessage(new ApiError(409, 'Change deadline passed'))).toContain('délai');
    expect(nextBoxErrorMessage(new ApiError(404, 'No active subscription'))).toContain('Aucun abonnement');
  });

  it('keeps the network message and falls back otherwise', () => {
    expect(nextBoxErrorMessage(new ApiError(0, 'Connexion au serveur impossible'))).toBe(
      'Connexion au serveur impossible',
    );
    expect(nextBoxErrorMessage(new ApiError(502, 'x'))).toContain('Réessayez');
    expect(nextBoxErrorMessage(new Error('boom'))).toContain('Réessayez');
  });
});
