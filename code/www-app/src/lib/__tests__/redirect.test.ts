import { validatePassword } from '@/lib/password';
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
    expect(safeNextPath(undefined)).toBe('/');
  });
});

describe('validatePassword', () => {
  it('enforces length and confirmation', () => {
    expect(validatePassword('short', 'short')).toMatch(/entre 10 et 72/);
    expect(validatePassword('a'.repeat(73), 'a'.repeat(73))).toMatch(/entre 10 et 72/);
    expect(validatePassword('longenough1', 'different11')).toMatch(/correspondent pas/);
    expect(validatePassword('longenough1', 'longenough1')).toBeNull();
  });
});
