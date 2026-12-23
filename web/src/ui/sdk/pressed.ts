import { useEffect, useState, type RefObject } from 'react'
import { pressPoint, type PressPoint } from '../pressPoint'

const POINTER = 2
const FINGER = 16

type Anchor = { getBoundingClientRect: () => DOMRect }

/** The room around a press that a menu hangs from, so that no item lies under the pointer or behind the finger. */
export const reachOf = ({ x, y, touch }: PressPoint): Anchor => {
  const reach = touch ? FINGER : POINTER
  return { getBoundingClientRect: () => new DOMRect(x - reach, y - reach, 2 * reach, 2 * reach) }
}

const takePoint = (): PressPoint | null => {
  const at = pressPoint.get()
  pressPoint.set(null)
  return at
}

type Hung = { open: boolean; anchor: Anchor | null }

const shut = (was: Hung): Hung => ({ ...was, open: false })

type Pressed = {
  onOpenChange: (open: boolean) => void
  close: () => void
  place: { anchor: Anchor; side: 'bottom'; align: 'start'; sideOffset: number } | null
}

/** Lets a menu that has a button open where the right button was pressed: its content takes `place` over its own.
 * Such a menu closes when the page moves, and the head of `panel` stays marked as long as it is open. */
export const usePressed = (onClose: () => void, panel?: RefObject<HTMLElement | null>): Pressed => {
  const [{ open, anchor }, setHung] = useState<Hung>({ open: false, anchor: null })
  const pressed = open && anchor !== null
  useEffect(
    function markThePanel() {
      const head = pressed ? panel?.current?.querySelector(':scope > header') : null
      head?.setAttribute('data-context-open', '')
      return () => head?.removeAttribute('data-context-open')
    },
    [pressed, panel],
  )
  useEffect(
    function leaveWithThePage() {
      if (!pressed) return undefined
      const leave = (): void => {
        setHung(shut)
        onClose()
      }
      addEventListener('wheel', leave, { passive: true })
      addEventListener('resize', leave)
      return () => {
        removeEventListener('wheel', leave)
        removeEventListener('resize', leave)
      }
    },
    [pressed, onClose],
  )
  return {
    onOpenChange: (next) => {
      const at = next ? takePoint() : null
      setHung(next ? { open: true, anchor: at && reachOf(at) } : shut)
    },
    close: () => {
      setHung(shut)
      onClose()
    },
    place: anchor && { anchor, side: 'bottom', align: 'start', sideOffset: 0 },
  }
}
