import { useEffect } from 'react'

export type ShortcutAction =
  | 'overview'
  | 'runs'
  | 'prs'
  | 'repos'
  | 'insights'
  | 'failures'
  | 'logs'
  | 'trends'
  | 'local'
  | 'settings'
  | 'search'
  | 'palette'
  | 'sidebar'
  | 'help'
  | 'assistant'

export type Resolved = { action: ShortcutAction | null; armed: boolean }

const afterG: Record<string, ShortcutAction> = {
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
}

export const resolveKey = (armed: boolean, key: string, ai = false): Resolved => {
  if (armed) return { action: afterG[key] ?? null, armed: false }
  if (key === 'g') return { action: null, armed: true }
  if (key === '/') return { action: 'search', armed: false }
  if (key === '[') return { action: 'sidebar', armed: false }
  if (key === '?') return { action: 'help', armed: false }
  if (key === 'a' && ai) return { action: 'assistant', armed: false }
  return { action: null, armed: false }
}

export const paletteHint: string =
  typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.userAgent) ? '⌘K' : 'Ctrl K'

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
