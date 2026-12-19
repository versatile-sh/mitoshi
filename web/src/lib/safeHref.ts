/** Returns the url only when it is an http or https address; anything else (data:, javascript:, malformed) yields undefined. */
export const safeHref = (url: string | null | undefined): string | undefined => {
  if (!url) return undefined
  try {
    const { protocol } = new URL(url)
    return protocol === 'https:' || protocol === 'http:' ? url : undefined
  } catch {
    return undefined
  }
}
