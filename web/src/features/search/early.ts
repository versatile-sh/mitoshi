const FIELD = '[data-slot="palette-field"] input'

type Key = Pick<KeyboardEvent, 'key' | 'ctrlKey' | 'metaKey' | 'altKey' | 'isComposing'>

/** What a text becomes with one more key; null for a key that writes nothing. */
export const withKey = (text: string, key: Key): string | null => {
  if (key.ctrlKey || key.metaKey || key.altKey || key.isComposing) return null
  if (key.key === 'Backspace') return text.slice(0, -1)
  return key.key.length === 1 ? text + key.key : null
}

/** Takes the keys over from the small script that hears them before the app is there. When they asked for the search, `onAsked` gets what was typed since. */
export const takeKeys = (onAsked: (typed: string) => void): void => {
  dispatchEvent(new CustomEvent('takekeys', { detail: onAsked }))
}

/** Between the shortcut and the first frame of the field the keys belong to the search already: they are kept for the field, after what was `typed` before, and never act on the page. */
export const holdKeys = (
  typed: string,
  onText: (text: string) => void,
  onClose: () => void,
): (() => void) => {
  let text = typed
  const onKey = (e: KeyboardEvent): void => {
    const field = document.querySelector<HTMLInputElement>(FIELD)
    if (field) {
      if (document.activeElement === document.body) field.focus()
      return
    }
    const next = withKey(text, e)
    if (next === null && e.key !== 'Escape') return
    e.preventDefault()
    e.stopImmediatePropagation()
    if (next === null) {
      onClose()
      return
    }
    text = next
    onText(text)
  }
  addEventListener('keydown', onKey, { capture: true })
  return () => removeEventListener('keydown', onKey, { capture: true })
}
