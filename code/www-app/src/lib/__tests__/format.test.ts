import { formatCount, parisToday, percent, weekdayInitial } from '../format';

describe('weekdayInitial', () => {
  it('returns the French initial of the weekday', () => {
    expect(weekdayInitial('2026-12-14')).toBe('L');
    expect(weekdayInitial('2026-12-20T10:00:00Z')).toBe('D');
    expect(weekdayInitial('nope')).toBe('');
  });
});

describe('parisToday', () => {
  it('uses the Paris calendar day', () => {
    expect(parisToday(new Date('2026-12-12T23:30:00Z'))).toBe('2026-12-13');
  });
});

describe('formatCount', () => {
  it('shows the exact count up to 9', () => {
    expect(formatCount(3)).toBe('3');
    expect(formatCount(9)).toBe('9');
  });

  it('caps above 9', () => {
    expect(formatCount(10)).toBe('9+');
  });
});

describe('percent', () => {
  it('rounds and clamps a ratio', () => {
    expect(percent(0.834)).toBe(83);
    expect(percent(2)).toBe(100);
    expect(percent(-1)).toBe(0);
  });

  it('falls back to 0 for non finite values', () => {
    expect(percent(Number.NaN)).toBe(0);
  });
});
