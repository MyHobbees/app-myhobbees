import { Colors, Palette, Tones } from '@/constants/theme';

import { boxThemes, themeById } from '../theme-style';

jest.mock('@/global.css', () => ({}), { virtual: true });
jest.mock('react-native', () => ({ Platform: { select: (map: Record<string, unknown>) => map.default } }));

describe('theme tokens', () => {
  it('exposes the same semantic keys in light and dark', () => {
    expect(Object.keys(Colors.dark).sort()).toEqual(Object.keys(Colors.light).sort());
  });

  it('keeps the brand palette values of the mockup', () => {
    expect(Palette.buttonYellow).toBe('#FBBD50');
    expect(Palette.cream).toBe('#FEF6E3');
    expect(Colors.light.primary).toBe(Palette.buttonYellow);
  });
});

describe('themeById tone', () => {
  it('gives every box theme a known tone', () => {
    for (const box of boxThemes) expect(Tones[box.tone]).toBeDefined();
  });

  it('falls back to the yellow tone for an unknown theme', () => {
    expect(themeById('Inconnu').tone).toBe('yellow');
  });
});
