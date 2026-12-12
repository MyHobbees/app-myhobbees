import { safeNextPath } from '@/lib/redirect';

describe('safeNextPath', () => {
  it('keeps internal paths', () => {
    expect(safeNextPath('/tutorial/3')).toBe('/tutorial/3');
    expect(safeNextPath(['/box/2', '/x'])).toBe('/box/2');
  });

  it('rejects external, protocol-relative and login targets', () => {
    expect(safeNextPath('https://evil.test')).toBe('/');
    expect(safeNextPath('//evil.test')).toBe('/');
    expect(safeNextPath('/connexion')).toBe('/');
    expect(safeNextPath('/\\evil.test')).toBe('/');
    expect(safeNextPath(undefined)).toBe('/');
  });
});
