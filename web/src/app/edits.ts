const KEY = 'mitoshi:edits'

const read = (): URLSearchParams => {
  try {
    return new URLSearchParams(sessionStorage.getItem(KEY) ?? '')
  } catch {
    return new URLSearchParams()
  }
}

/** Remembers for this tab, also when the app loads again, what the reader set under a key of the part every page has in common, and when; `said` is empty once it was taken away. */
export const keepEdit = (key: string, said: string, at: number): void => {
  const all = read()
  all.set(key, `${at} ${said}`)
  try {
    sessionStorage.setItem(KEY, all.toString())
  } catch {
    return
  }
}

/** What the reader set or took away after `since`, by key. */
export const editsSince = (since: number): [key: string, said: string][] =>
  [...read()].flatMap(([key, text]): [string, string][] => {
    const [at, said = ''] = text.split(' ')
    return Number(at) > since ? [[key, said]] : []
  })
