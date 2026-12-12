import type { ToneName } from '@/constants/theme';

export type BoxTheme = {
  tone: ToneName;
  id: string;
  name: string;
  emoji: string;
  gradient: readonly [string, string];
};

export const boxThemes: BoxTheme[] = [
  { id: 'crochet', tone: 'pink', name: 'Crochet', emoji: '🧶', gradient: ['#EF476F', '#A62943'] },
  { id: 'tricot', tone: 'blue', name: 'Tricot', emoji: '🧣', gradient: ['#3C7E86', '#2E5E63'] },
  { id: 'broderie', tone: 'yellow', name: 'Broderie', emoji: '🪡', gradient: ['#D2607A', '#A62943'] },
  { id: 'macrame', tone: 'blue', name: 'Macramé', emoji: '🪢', gradient: ['#B37F44', '#6D4D2E'] },
  { id: 'peinture', tone: 'yellow', name: 'Peinture par numéros', emoji: '🎨', gradient: ['#F9C74F', '#C79A2A'] },
  { id: 'bijoux', tone: 'green', name: 'Bijoux en perles', emoji: '📿', gradient: ['#8FBFA0', '#4E6E58'] },
  { id: 'origami', tone: 'pink', name: 'Origami', emoji: '🦢', gradient: ['#F2A0B5', '#EF476F'] },
  { id: 'scrapbooking', tone: 'pink', name: 'Scrapbooking', emoji: '📔', gradient: ['#E8A87C', '#C4766A'] },
  { id: 'argile', tone: 'yellow', name: 'Modelage argile', emoji: '🏺', gradient: ['#A9836B', '#6D4D2E'] },
  { id: 'bougies', tone: 'green', name: 'Bougies', emoji: '🕯️', gradient: ['#F4B942', '#D9922F'] },
  { id: 'savonnerie', tone: 'blue', name: 'Savonnerie', emoji: '🧼', gradient: ['#7FC6D6', '#3C7E86'] },
  { id: 'aquarelle', tone: 'pink', name: 'Aquarelle', emoji: '🖌️', gradient: ['#6FB8CF', '#7D6FB3'] },
];

const fallbackStyle = { tone: 'yellow', emoji: '🐝', gradient: ['#F9C74F', '#C79A2A'] } as const;

export function slugify(value: string): string {
  return value
    .normalize('NFD')
    .replace(/[̀-ͯ]/g, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '');
}

export function themeById(theme: string): BoxTheme {
  const slug = slugify(theme);
  const known = boxThemes.find((t) => t.id === slug || slugify(t.name) === slug);
  return known ?? { id: slug, name: theme, ...fallbackStyle };
}
