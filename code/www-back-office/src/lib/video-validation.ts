export const MAX_VIDEO_BYTES = 2 * 1024 * 1024 * 1024

const ALLOWED_TYPES: Record<string, string[]> = {
  'video/mp4': ['.mp4'],
  'video/quicktime': ['.mov'],
}

export function validateVideoFile(file: File): string | null {
  const extensions = ALLOWED_TYPES[file.type]
  if (!extensions) return 'Format non supporté : MP4 ou MOV uniquement'
  const name = file.name.toLowerCase()
  if (!extensions.some((ext) => name.endsWith(ext))) {
    return 'L’extension du fichier ne correspond pas à son format'
  }
  if (file.size <= 0) return 'Le fichier est vide'
  if (file.size > MAX_VIDEO_BYTES) return 'Fichier trop volumineux : 2 Go maximum'
  return null
}
