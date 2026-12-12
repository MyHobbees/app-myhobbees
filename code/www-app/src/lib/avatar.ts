export const AVATAR_MAX_BYTES = 5 * 1024 * 1024;
export const AVATAR_CONTENT_TYPES = ['image/jpeg', 'image/png', 'image/webp'] as const;

export const AVATAR_FORMAT_ERROR = 'Format non supporté (jpeg, png ou webp)';
export const AVATAR_SIZE_ERROR = 'Image trop lourde (5 Mo maximum)';
export const USERNAME_ERROR = "Le nom d'utilisateur doit faire 3 à 30 caractères : lettres, chiffres, « . » et « _ »";

const USERNAME_PATTERN = /^[A-Za-z0-9._]{3,30}$/;

const PALETTE = ['#F2994A', '#CD6581', '#2F80ED', '#8E5AA8', '#C4841D', '#2D9CDB'];

export function validateAvatarAsset(asset: { mimeType?: string | null; fileSize?: number | null }): string | null {
  if (!asset.mimeType || !(AVATAR_CONTENT_TYPES as readonly string[]).includes(asset.mimeType)) {
    return AVATAR_FORMAT_ERROR;
  }
  if (asset.fileSize != null && asset.fileSize > AVATAR_MAX_BYTES) return AVATAR_SIZE_ERROR;
  return null;
}

export function isValidUsername(username: string): boolean {
  return USERNAME_PATTERN.test(username);
}

export function initialsOf(name: string | null | undefined): string {
  const words = (name ?? '').trim().split(/\s+/).filter(Boolean);
  if (words.length === 0) return '?';
  const letters = words.length === 1 ? words[0].slice(0, 2) : words[0][0] + words[words.length - 1][0];
  return letters.toUpperCase();
}

export function paletteColorFor(seed: string | null | undefined): string {
  const text = seed ?? '';
  let hash = 0;
  for (let i = 0; i < text.length; i++) hash = (hash * 31 + text.charCodeAt(i)) >>> 0;
  return PALETTE[hash % PALETTE.length];
}
