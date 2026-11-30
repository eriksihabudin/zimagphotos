const IMAGE_EXTS = new Set([
  '.jpg',
  '.jpeg',
  '.png',
  '.gif',
  '.webp',
  '.avif',
  '.bmp',
])

const VIDEO_EXTS = new Set([
  '.mp4',
  '.mov',
  '.m4v',
  '.webm',
])

function getExt(nameOrPath: string): string {
  const idx = nameOrPath.lastIndexOf('.')
  if (idx < 0) return ''
  return nameOrPath.slice(idx).toLowerCase()
}

export function isPreviewableImage(nameOrPath: string): boolean {
  return IMAGE_EXTS.has(getExt(nameOrPath))
}

export function isPreviewableVideo(nameOrPath: string): boolean {
  return VIDEO_EXTS.has(getExt(nameOrPath))
}

export function getMediaPreviewUrl(path: string, thumb = true): string {
  const params = new URLSearchParams({ path })
  if (thumb) {
    params.set('thumb', '1')
  }
  return `/api/fs/preview?${params.toString()}`
}
