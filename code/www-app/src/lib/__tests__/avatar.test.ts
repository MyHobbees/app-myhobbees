import {
  AVATAR_FORMAT_ERROR,
  AVATAR_MAX_BYTES,
  AVATAR_SIZE_ERROR,
  initialsOf,
  isValidUsername,
  paletteColorFor,
  validateAvatarAsset,
} from '@/lib/avatar';

describe('validateAvatarAsset', () => {
  it('accepts jpeg, png and webp up to 5 MB', () => {
    expect(validateAvatarAsset({ mimeType: 'image/jpeg', fileSize: 1000 })).toBeNull();
    expect(validateAvatarAsset({ mimeType: 'image/webp', fileSize: AVATAR_MAX_BYTES })).toBeNull();
    expect(validateAvatarAsset({ mimeType: 'image/png' })).toBeNull();
  });

  it('refuses a PDF', () => {
    expect(validateAvatarAsset({ mimeType: 'application/pdf', fileSize: 1000 })).toBe(AVATAR_FORMAT_ERROR);
    expect(validateAvatarAsset({ fileSize: 1000 })).toBe(AVATAR_FORMAT_ERROR);
  });

  it('refuses a 20 MB file', () => {
    expect(validateAvatarAsset({ mimeType: 'image/jpeg', fileSize: 20 * 1024 * 1024 })).toBe(AVATAR_SIZE_ERROR);
  });
});

describe('isValidUsername', () => {
  it('follows the 3-30 letters, digits, dot and underscore rule', () => {
    expect(isValidUsername('bee.keeper_01')).toBe(true);
    expect(isValidUsername('ab')).toBe(false);
    expect(isValidUsername('a'.repeat(31))).toBe(false);
    expect(isValidUsername('with space')).toBe(false);
    expect(isValidUsername('dash-es')).toBe(false);
  });
});

describe('initialsOf', () => {
  it('uses first and last word initials', () => {
    expect(initialsOf('Camille Martin')).toBe('CM');
    expect(initialsOf('camille')).toBe('CA');
    expect(initialsOf('  ')).toBe('?');
    expect(initialsOf(null)).toBe('?');
  });
});

describe('paletteColorFor', () => {
  it('is stable per seed', () => {
    expect(paletteColorFor('camille')).toBe(paletteColorFor('camille'));
    expect(paletteColorFor('camille')).toMatch(/^#[0-9A-F]{6}$/);
  });
});
