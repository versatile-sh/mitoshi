import type { Request } from './types'

const parse = (url: string): URL | null => {
  try {
    return new URL(url)
  } catch {
    return null
  }
}

/** The origin most requests of a test went to, which is the app under test; empty when there is none. */
export const homeOf = (requests: readonly Pick<Request, 'url'>[]): string => {
  const counts = new Map<string, number>()
  for (const r of requests) {
    const origin = parse(r.url)?.origin
    if (origin && origin !== 'null') counts.set(origin, (counts.get(origin) ?? 0) + 1)
  }
  let home = ''
  for (const [origin, n] of counts) if (n > (counts.get(home) ?? 0)) home = origin
  return home
}

/** An address for a row: only its path at home, with the host for any other place. */
export const shortUrl = (url: string, home: string): string => {
  const at = parse(url)
  if (!at || at.origin === 'null') return url
  const path = `${at.pathname}${at.search}`
  return at.origin === home ? path : `${at.host}${path}`
}
