import { useEffect } from 'react'

/** The page each key opens after `g`. */
export const PAGE_KEYS = {
  o: 'overview',
  r: 'runs',
  p: 'prs',
  R: 'repos',
  i: 'insights',
  f: 'failures',
  l: 'logs',
  t: 'trends',
  m: 'local',
  s: 'settings',
} as const

export type ShortcutAction =
  | (typeof PAGE_KEYS)[keyof typeof PAGE_KEYS]
  | 'search'
  | 'palette'
  | 'sidebar'
  | 'help'
  | 'assistant'

export type Resolved = { action: ShortcutAction | null; armed: boolean }

const afterG: Readonly<Record<string, ShortcutAction>> = PAGE_KEYS

export const resolveKey = (armed: boolean, key: string, ai = false): Resolved => {
  if (armed) return { action: afterG[key] ?? null, armed: false }
  if (key === 'g') return { action: null, armed: true }
  if (key === '/') return { action: 'search', armed: false }
  if (key === '[') return { action: 'sidebar', armed: false }
  if (key === '?') return { action: 'help', armed: false }
  if (key === 'a' && ai) return { action: 'assistant', armed: false }
  return { action: null, armed: false }
}

/** Whether the keyboard of the reader names its keys as Apple does. */
export const isMac: boolean =
  typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.userAgent)

export const paletteHint: string = isMac ? '⌘K' : 'Ctrl K'

export const isPaletteCombo = (e: { key: string; ctrlKey: boolean; metaKey: boolean }): boolean =>
  (e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k'

const isTyping = (t: EventTarget | null): boolean =>
  t instanceof HTMLElement && (t.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(t.tagName))

const ARM_MS = 1200

export const useShortcuts = (onAction: (a: ShortcutAction) => void, ai = false): void => {
  useEffect(() => {
    let armed = false
    let timer: ReturnType<typeof setTimeout> | undefined
    const onKey = (e: KeyboardEvent) => {
      if (isPaletteCombo(e)) {
        e.preventDefault()
        onAction('palette')
        return
      }
      if (e.metaKey || e.ctrlKey || e.altKey || isTyping(e.target)) return
      const r = resolveKey(armed, e.key, ai)
      armed = r.armed
      clearTimeout(timer)
      if (r.armed)
        timer = setTimeout(() => {
          armed = false
        }, ARM_MS)
      if (r.action) {
        e.preventDefault()
        onAction(r.action)
      }
    }
    addEventListener('keydown', onKey)
    return () => {
      removeEventListener('keydown', onKey)
      clearTimeout(timer)
    }
  }, [onAction, ai])
}
