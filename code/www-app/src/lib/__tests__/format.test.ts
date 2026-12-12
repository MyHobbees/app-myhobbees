import { formatCount, percent } from '../format';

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
