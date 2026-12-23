/** How a page asks the server: `fresh` makes it ask GitHub before it answers, `held` takes what the server has since it said that something changed, and `ahead` is for what nobody opened yet: all of the answer from what the server has, or none. */
export type ReadMode = 'fresh' | 'held' | 'ahead'

/** The most addresses whose queries are remembered, and the most answers that nobody opened; the oldest make room. */
export const MOST_ADDRESSES = 2048

let asking: ReadMode | null = null
const modes = new WeakMap<AbortSignal, ReadMode | null>()
const askers = new Map<string, ReadonlySet<string>>()
const early = new Set<string>()

/** Runs `ask`; the queries it starts are answered in the way of `how`, or, with null, at once from what the server holds. */
export const readAs = <T>(how: ReadMode | null, ask: () => T): T => {
  const before = asking
  asking = how
  try {
    return ask()
  } finally {
    asking = before
  }
}

/** The way in which one run of a query reads: that of the `readAs` around its first request, also for the requests that follow. */
export const howOf = (signal: AbortSignal): ReadMode | null => {
  const known = modes.get(signal)
  if (known !== undefined) return known
  modes.set(signal, asking)
  return asking
}

const trim = (kept: Map<string, unknown> | Set<string>): void => {
  const oldest = kept.keys().next()
  if (kept.size > MOST_ADDRESSES && !oldest.done) kept.delete(oldest.value)
}

/** Remembers that the query `key` asked the server for `address`. */
export const noteAsked = (address: string, key: string): void => {
  const before = askers.get(address)
  askers.delete(address)
  askers.set(address, before?.has(key) ? before : new Set(before).add(key))
  trim(askers)
}

/** Remembers whether the answer of the query `key` was read ahead and nobody opened it since. */
export const noteEarly = (key: string, is: boolean): void => {
  early.delete(key)
  if (!is) return
  early.add(key)
  trim(early)
}

/** Whether the answer of the query `key` was read ahead and nobody opened it since. */
export const isEarly = (key: string): boolean => early.has(key)

/** The queries that asked the server for `address`. */
export const askersOf = (address: string): ReadonlySet<string> => askers.get(address) ?? new Set()
