const slugOf = (title: string): string =>
  title
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .slice(0, 60)
    .replace(/^-+|-+$/g, '')

/** `mitoshi-<title>-<time>.<ext>`, with the time written without colons so every system accepts it. */
export const fileName = (title: string, ext: string, now: number): string =>
  `mitoshi-${slugOf(title) || 'chart'}-${new Date(now).toISOString().slice(0, 19).replaceAll(':', '-')}Z.${ext}`

/** Saves a file that the browser made itself, without a request. */
export const saveFile = (name: string, body: Blob): void => {
  const url = URL.createObjectURL(body)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  document.body.append(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}
