export const PASSWORD_MIN = 10;
export const PASSWORD_MAX = 72;

export function validatePassword(password: string, confirm: string): string | null {
  if (password.length < PASSWORD_MIN || password.length > PASSWORD_MAX) {
    return `Le mot de passe doit faire entre ${PASSWORD_MIN} et ${PASSWORD_MAX} caractères.`;
  }
  if (password !== confirm) return 'Les mots de passe ne correspondent pas.';
  return null;
}
