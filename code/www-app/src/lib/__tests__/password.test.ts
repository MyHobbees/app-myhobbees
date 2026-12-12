import { validatePassword } from '@/lib/password';

describe('validatePassword', () => {
  it('enforces length and confirmation', () => {
    expect(validatePassword('short', 'short')).toMatch(/entre 10 et 72/);
    expect(validatePassword('a'.repeat(73), 'a'.repeat(73))).toMatch(/entre 10 et 72/);
    expect(validatePassword('longenough1', 'different11')).toMatch(/correspondent pas/);
    expect(validatePassword('longenough1', 'longenough1')).toBeNull();
  });
});
