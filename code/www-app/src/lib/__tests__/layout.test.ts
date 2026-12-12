import {
  DESKTOP_BREAKPOINT,
  gridItemWidth,
  isDesktopWidth,
} from '../layout';

describe('isDesktopWidth', () => {
  it('switches at the breakpoint', () => {
    expect(isDesktopWidth(DESKTOP_BREAKPOINT - 1)).toBe(false);
    expect(isDesktopWidth(DESKTOP_BREAKPOINT)).toBe(true);
    expect(isDesktopWidth(1440)).toBe(true);
  });
});

describe('gridItemWidth', () => {
  it('returns the full width for one column', () => {
    expect(gridItemWidth(600, 1, 16)).toBe(600);
  });

  it('splits the width minus gaps', () => {
    expect(gridItemWidth(1000, 3, 20)).toBe(320);
  });

  it('floors so a row never overflows', () => {
    expect(gridItemWidth(1000, 3, 16)).toBe(322);
  });

  it('returns 0 before the container is measured', () => {
    expect(gridItemWidth(0, 3, 16)).toBe(0);
  });
});
