import { addressOf, onPlace, place } from './address'
import { createExternalStore } from '../lib/externalStore'

const SEEN = 'mitoshi:versions'
const PLACES = 'mitoshi:places'
const AGAIN = 'mitoshi:again'
const AGAIN_MS = 60_000
const MOST_SEEN = 20
const LOOK_MS = 400
const PAUSE_MS = 4000
const RETURN_MS = 5000
const HANDS = ['pointerdown', 'keydown', 'wheel', 'touchmove'] as const
const INPUTS = ['pointermove', ...HANDS] as const
const OPEN = '[role="dialog"], [role="alertdialog"], [role="menu"], dialog[open]'
const WORDS = 'textarea, input:not([type="search"], [type="checkbox"], [type="radio"], [role="combobox"])'

type Place = { path: string; top: number }
type Kept = { at: string; places: Place[] }

/** The script a page starts with; its name changes with every build of the app. */
export const scriptOf = (html: string): string | null =>
  /<script\b[^>]*\btype="module"[^>]*\bsrc="([^"]+)"/.exec(html)?.[1] ?? null

const running = (): string | null =>
  document.querySelector('script[type="module"][src]')?.getAttribute('src') ?? null

const seen = (): string[] => (sessionStorage.getItem(SEEN) ?? '').split(' ').filter(Boolean)

/** The start script of a newer version than the one on screen, once the server hands one out. */
export const versionStore = createExternalStore<string | null>(null)

/** Asks the server for its page and remembers a version that this tab neither runs nor ever ran, so two servers never throw it back and forth. */
export const lookForVersion = async (): Promise<void> => {
  const now = running()
  if (now === null) return
  const page = await fetch('/', { cache: 'no-store' }).then(
    (r) => (r.ok ? r.text() : ''),
    () => '',
  )
  const next = scriptOf(page)
  if (next !== null && next !== now && !seen().includes(next)) versionStore.set(next)
}

const pathOf = (el: Element): string => {
  const steps: string[] = []
  let at = el
  while (!at.id && at.parentElement) {
    steps.unshift(`:nth-child(${[...at.parentElement.children].indexOf(at) + 1})`)
    at = at.parentElement
  }
  return [at.id ? `#${CSS.escape(at.id)}` : ':root', ...steps].join(' > ')
}

const placesNow = (): Place[] =>
  [...document.querySelectorAll('#content, #content *')]
    .filter((el) => el.scrollTop > 0)
    .map((el) => ({ path: pathOf(el), top: el.scrollTop }))

/** Loads the newer version, at the place `to` or where the reader is now. */
export const loadVersion = (next: string, to: string = place()): void => {
  const known = [...seen(), running() ?? '', next].filter(Boolean)
  sessionStorage.setItem(SEEN, [...new Set(known)].slice(-MOST_SEEN).join(' '))
  if (to !== place()) {
    location.assign(addressOf(to))
    return
  }
  const kept: Kept = { at: to, places: placesNow() }
  sessionStorage.setItem(PLACES, JSON.stringify(kept))
  location.reload()
}

/** Loads this version anew, for a piece of it that never arrived. */
export const loadAgain = (to?: string): void => {
  sessionStorage.setItem(AGAIN, String(Date.now()))
  loadVersion(running() ?? '', to)
}

/** Whether a page that loads anew would have the piece in `file`: it can be had now, and no page of this tab loaded anew for one in the last minute. */
export const canLoadAgain = async (file: string | null): Promise<boolean> => {
  if (Date.now() - Number(sessionStorage.getItem(AGAIN) ?? 0) < AGAIN_MS) return false
  if (file === null) return navigator.onLine
  return fetch(file).then(
    (r) => r.ok,
    () => false,
  )
}

const isKept = (v: unknown): v is Kept =>
  typeof v === 'object' && v !== null && 'at' in v && 'places' in v && Array.isArray(v.places)

const keptPlaces = (): Place[] => {
  const text = sessionStorage.getItem(PLACES)
  sessionStorage.removeItem(PLACES)
  if (text === null) return []
  const kept: unknown = JSON.parse(text)
  return isKept(kept) && kept.at === place() ? kept.places : []
}

/** After `loadVersion`, puts every list back to where it stood as soon as it is long enough, unless the reader moves first. */
export const returnToPlaces = (): void => {
  let left = keptPlaces()
  if (left.length === 0) return
  const stop = (): void => {
    clearInterval(timer)
    for (const t of HANDS) removeEventListener(t, stop, true)
  }
  const end = performance.now() + RETURN_MS
  const timer = setInterval(() => {
    left = left.filter(({ path, top }) => {
      const el = document.querySelector(path)
      if (!el || el.scrollHeight - el.clientHeight < top) return true
      el.scrollTop = top
      return false
    })
    if (left.length === 0 || performance.now() > end) stop()
  }, 60)
  for (const t of HANDS) addEventListener(t, stop, true)
}

const written = new Set<HTMLInputElement | HTMLTextAreaElement>()

const holdsWords = (): boolean => [...written].some((field) => field.isConnected && field.value !== '')

/** Remembers the fields that hold words a new page would lose, and looks for a newer version when the reader comes back. */
export const watchVersion = (): void => {
  addEventListener(
    'input',
    ({ target }) => {
      const field = target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement
      if (field && target.matches(WORDS)) written.add(target)
    },
    true,
  )
  onPlace(() => written.clear())
  addEventListener('submit', () => written.clear(), true)
  addEventListener('focus', () => void lookForVersion())
  document.addEventListener('visibilitychange', () => {
    if (!document.hidden) void lookForVersion()
  })
}

const isInUse = (away: boolean): boolean =>
  holdsWords() || document.querySelector(OPEN) !== null || (!away && getSelection()?.isCollapsed === false)

/** Calls `run` once nobody uses the page: at once in a window without focus, else after four quiet seconds. Returns how to stop. */
export const whenPaused = (run: () => void): (() => void) => {
  let last = performance.now()
  const touch = (): void => {
    last = performance.now()
  }
  const stop = (): void => {
    clearInterval(timer)
    for (const t of INPUTS) removeEventListener(t, touch, true)
  }
  const timer = setInterval(() => {
    const away = document.hidden || !document.hasFocus()
    if (isInUse(away) || (!away && performance.now() - last < PAUSE_MS)) return
    stop()
    run()
  }, LOOK_MS)
  for (const t of INPUTS) addEventListener(t, touch, { capture: true, passive: true })
  return stop
}
