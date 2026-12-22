import { useEffect } from 'react'
import { KEYBOARD_FOCUS } from '../lib/keyboardFocus'

const MOVES: ReadonlySet<string> = new Set([
  'ArrowUp',
  'ArrowDown',
  'ArrowLeft',
  'ArrowRight',
  'Home',
  'End',
  'PageUp',
  'PageDown',
])

type KeyLike = { key: string; metaKey: boolean; ctrlKey: boolean; altKey: boolean }

/** The last input device as one flag: a key that moves the focus sets it and a pointer press clears it; letters, system keys and arrows inside a text field leave it alone. */
export const createModality = () => {
  let keyboard = false
  return {
    key(e: KeyLike, writing = false): void {
      if (e.metaKey || e.ctrlKey || e.altKey) return
      if (e.key === 'Tab' || (!writing && MOVES.has(e.key))) keyboard = true
    },
    pointer(): void {
      keyboard = false
    },
    rings: (): boolean => keyboard,
  }
}

const isWriting = (t: EventTarget | null): boolean =>
  t instanceof HTMLElement &&
  (t.isContentEditable || t.matches('textarea, input:not([type="radio"], [type="checkbox"], [type="range"])'))

/** Marks the element the keyboard focused, so a ring shows for it alone: never after a click, a script that ran after one, or a window that comes back to the front. */
export const useInputModality = (): void => {
  useEffect(function markTheFocusOfTheKeyboard() {
    const modality = createModality()
    const root = document.documentElement
    let leftOn: EventTarget | null = null
    const onKey = (e: KeyboardEvent) => {
      modality.key(e, isWriting(e.target))
      if (modality.rings()) root.dataset['input'] = 'keyboard'
    }
    const onPointer = () => {
      modality.pointer()
      root.dataset['input'] = 'pointer'
      document.activeElement?.removeAttribute(KEYBOARD_FOCUS)
    }
    const onFocusIn = (e: FocusEvent) => {
      const same = e.target === leftOn
      leftOn = null
      if (!same && modality.rings() && e.target instanceof Element) e.target.setAttribute(KEYBOARD_FOCUS, '')
    }
    const onFocusOut = (e: FocusEvent) => {
      if (!document.hasFocus()) leftOn = e.target
      else if (e.target instanceof Element) e.target.removeAttribute(KEYBOARD_FOCUS)
    }
    addEventListener('keydown', onKey, true)
    addEventListener('pointerdown', onPointer, true)
    addEventListener('focusin', onFocusIn, true)
    addEventListener('focusout', onFocusOut, true)
    return () => {
      removeEventListener('keydown', onKey, true)
      removeEventListener('pointerdown', onPointer, true)
      removeEventListener('focusin', onFocusIn, true)
      removeEventListener('focusout', onFocusOut, true)
      document.activeElement?.removeAttribute(KEYBOARD_FOCUS)
      delete root.dataset['input']
    }
  }, [])
}
