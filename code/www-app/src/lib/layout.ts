export const DESKTOP_BREAKPOINT = 1024;
export const DESKTOP_MAX_WIDTH = 1200;
export const DESKTOP_GRID_COLUMNS = 3;

export function isDesktopWidth(width: number): boolean {
  return width >= DESKTOP_BREAKPOINT;
}

export function gridColumns(width: number): number {
  return isDesktopWidth(width) ? DESKTOP_GRID_COLUMNS : 1;
}

export function gridItemWidth(containerWidth: number, columns: number, gap: number): number {
  if (columns <= 1 || containerWidth <= 0) return containerWidth;
  return Math.floor((containerWidth - gap * (columns - 1)) / columns);
}
