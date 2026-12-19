import { useEffect } from 'react'

const MARK = 'data-keyboard-focus'

type KeyLike = { metaKey: boolean; ctrlKey: boolean; altKey: boolean }

/** The last input device as one flag: a key press without a modifier sets it, any pointer press clears it. */
export const createModality = () => {
  let keyboard = false
  return {
    key(e: KeyLike): void {
      if (!e.metaKey && !e.ctrlKey && !e.altKey) keyboard = true
    },
    pointer(): void {
      keyboard = false
    },
    rings: (): boolean => keyboard,
  }
}

/** Marks the element the keyboard focused, so the focus ring shows for it alone: never after a click, a tap or a script that ran after one. */
export const useInputModality = (): void => {
  useEffect(() => {
    const modality = createModality()
    const root = document.documentElement
    const onKey = (e: KeyboardEvent) => {
      modality.key(e)
      if (modality.rings()) root.dataset['input'] = 'keyboard'
    }
    const onPointer = () => {
      modality.pointer()
      root.dataset['input'] = 'pointer'
      document.activeElement?.removeAttribute(MARK)
    }
    const onFocusIn = (e: FocusEvent) => {
      if (modality.rings() && e.target instanceof Element) e.target.setAttribute(MARK, '')
    }
    const onFocusOut = (e: FocusEvent) => {
      if (e.target instanceof Element) e.target.removeAttribute(MARK)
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
      document.activeElement?.removeAttribute(MARK)
      delete root.dataset['input']
    }
  }, [])
}
