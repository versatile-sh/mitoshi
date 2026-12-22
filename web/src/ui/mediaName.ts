/** The name of a file, or nothing when it only repeats its kind, such as `video.webm` for a video. */
export const ownName = (kind: string, name: string): string =>
  name.replace(/\.[a-z0-9]+$/i, '').toLowerCase() === kind.toLowerCase() ? '' : name
