import { vi } from 'vite-plus/test'

type Entry = { url: URL; state: unknown }

/** A browser that has only an address bar and a history, for the code that reads and writes the address. `vi.unstubAllGlobals` closes it. */
export const openBrowser = (address: string) => {
  const hearers = new Map<string, Set<() => void>>()
  const reload = vi.fn()
  const assign = vi.fn()
  let before: Entry[] = []
  let entry: Entry = { url: new URL(address, 'https://ci.example'), state: null }

  const emit = (type: string): void => hearers.get(type)?.forEach((hear) => hear())
  const write = (state: unknown, to: string | undefined): void => {
    entry = { url: new URL(to ?? '', entry.url), state }
  }

  vi.stubGlobal('location', {
    reload,
    assign,
    get href() {
      return entry.url.href
    },
    get origin() {
      return entry.url.origin
    },
    get pathname() {
      return entry.url.pathname
    },
    get search() {
      return entry.url.search
    },
    get hash() {
      return entry.url.hash
    },
  })
  vi.stubGlobal('history', {
    get state() {
      return entry.state
    },
    get length() {
      return before.length + 1
    },
    pushState: (state: unknown, _title: string, to?: string) => {
      before = [...before, entry]
      write(state, to)
    },
    replaceState: (state: unknown, _title: string, to?: string) => write(state, to),
  })
  vi.stubGlobal('window', globalThis)
  vi.stubGlobal('addEventListener', (type: string, hear: () => void) => {
    hearers.set(type, (hearers.get(type) ?? new Set()).add(hear))
  })
  vi.stubGlobal('removeEventListener', (type: string, hear: () => void) => hearers.get(type)?.delete(hear))

  return {
    assign,
    reload,
    /** What stands in the address bar after the host. */
    bar: () => `${entry.url.pathname}${entry.url.search}${entry.url.hash}`,
    /** The person goes to another part of the same document, such as an address of before the paths. */
    follow: (hash: string) => {
      before = [...before, entry]
      entry = { url: new URL(hash, entry.url), state: null }
      emit('popstate')
      emit('hashchange')
    },
    back: () => {
      entry = before.at(-1) ?? entry
      before = before.slice(0, -1)
      emit('popstate')
    },
  }
}
