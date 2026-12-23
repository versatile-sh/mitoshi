const FIELD = '[data-slot="palette-field"] input'

type Key = Pick<KeyboardEvent, 'key' | 'ctrlKey' | 'metaKey' | 'altKey' | 'isComposing'>

/** What a key does to a search whose field is not there yet: it leaves another text, chooses, closes, or is kept from the page behind. */
type Early = { text: string } | 'choose' | 'close' | 'nothing'

const isApart = (key: Key): boolean => key.ctrlKey || key.metaKey || key.altKey || key.isComposing

const MOVES = /^(?:Tab|Home|End|Page|Arrow)/

/** What one more key does to the text that is typed so far; null for one that belongs to the browser or to a shortcut. */
export const withKey = (text: string, key: Key): Early | null => {
  if (isApart(key)) return null
  if (key.key === 'Enter') return 'choose'
  if (key.key === 'Escape') return 'close'
  if (key.key === 'Backspace') return { text: text.slice(0, -1) }
  if (key.key.length === 1) return { text: text + key.key }
  return MOVES.test(key.key) ? 'nothing' : null
}

/** What a paste leaves in a field of one line, after the text that is typed so far. */
export const withPaste = (text: string, pasted: string): string => text + pasted.replaceAll(/[\r\n]+/g, '')

/** Takes the keys over from the small script that hears them before the app is there. When they asked for the search, `onAsked` gets what was typed since. */
export const takeKeys = (onAsked: (typed: string) => void): void => {
  dispatchEvent(new CustomEvent('takekeys', { detail: onAsked }))
}

const fieldInPage = (): HTMLInputElement | null => document.querySelector<HTMLInputElement>(FIELD)

/** Whether a key that comes now would miss the field: the focus is on what is around it or, as long as it has not `arrived` once, on the page behind. */
const wouldMiss = (field: Element, arrived: boolean): boolean => {
  const at = document.activeElement
  if (!at || at.contains(field)) return at !== field
  return !arrived && !field.closest('[role="dialog"]')?.contains(at)
}

/** Keeps every key from the shortcut on for the search, wherever the focus is. Until the field is there, what is typed or pasted is kept after what was `typed` before, Enter waits, and nothing acts on the page behind.
 * After that, a key that would miss the field is handed to it. */
export const holdKeys = (
  typed: string,
  onText: (text: string) => void,
  onClose: () => void,
): (() => void) => {
  let text = typed
  let arrived = false
  let frame = 0

  const keep = (next: string): void => {
    text = next
    onText(next)
  }

  const choose = (key: KeyboardEvent): void => {
    const field = fieldInPage()
    if (field) field.dispatchEvent(key)
    else frame = requestAnimationFrame(() => choose(key))
  }

  const onFocus = (e: FocusEvent): void => {
    if (e.target instanceof Element && e.target.matches(FIELD)) arrived = true
  }

  const onKey = (e: KeyboardEvent): void => {
    const field = fieldInPage()
    if (field) {
      if ((arrived && isApart(e)) || !wouldMiss(field, arrived)) return
      e.stopImmediatePropagation()
      field.focus()
      if (!field.dispatchEvent(new KeyboardEvent(e.type, e))) e.preventDefault()
      return
    }
    const next = withKey(text, e)
    if (next === null) return
    e.preventDefault()
    e.stopImmediatePropagation()
    if (next === 'close') onClose()
    else if (frame === 0 && next === 'choose') choose(new KeyboardEvent(e.type, e))
    else if (frame === 0 && next !== 'nothing' && next !== 'choose') keep(next.text)
  }

  const onPaste = (e: ClipboardEvent): void => {
    if (fieldInPage()) return
    e.preventDefault()
    e.stopImmediatePropagation()
    if (frame === 0) keep(withPaste(text, e.clipboardData?.getData('text/plain') ?? ''))
  }

  addEventListener('focusin', onFocus, { capture: true })
  addEventListener('keydown', onKey, { capture: true })
  addEventListener('paste', onPaste, { capture: true })
  return () => {
    cancelAnimationFrame(frame)
    removeEventListener('focusin', onFocus, { capture: true })
    removeEventListener('keydown', onKey, { capture: true })
    removeEventListener('paste', onPaste, { capture: true })
  }
}
