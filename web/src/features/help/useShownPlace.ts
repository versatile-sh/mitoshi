import { useEffect, useRef, type RefObject } from 'react'
import { light } from '../../lib/light'
import { useHelp } from './helpStore'

const PANEL = '.help [role="tabpanel"]'

/** The room that a drawer keeps above and under what has the focus. */
const MARGIN = 16

/** What a view of Help begins with. */
const BEGINNING = 'h2, h3, p, dt'

let shown: HTMLElement | null = null

/** What takes the focus when Help opens at a text: the place on show, or the panel while its text is on the way. */
export const focusOfText = (): HTMLElement | null =>
  shown?.isConnected ? shown : document.querySelector<HTMLElement>(PANEL)

/** The first part of a place that fits the panel. A drawer brings the whole of what has the focus into sight, so of a place taller than itself it would show the end. */
const firstThatFits = (place: HTMLElement, room: number): HTMLElement => {
  const first = place.firstElementChild
  return place.offsetHeight > room && first instanceof HTMLElement ? firstThatFits(first, room) : place
}

/** The ref of a view of Help. Each time a place is asked for, it brings the element with this id into sight and lights it; with null it begins at its top, and with undefined it waits for its text.
 * The focus goes from the panel to the place, because a drawer scrolls to what has the focus and would push the text of a focused panel up by its margin. */
export const useShownPlace = <T extends HTMLElement>(id: string | null | undefined): RefObject<T | null> => {
  const { turn } = useHelp()
  const top = useRef<T>(null)
  useEffect(
    function showPlace() {
      if (id === undefined) return
      const target = id === null ? null : document.getElementById(id)
      ;(target ?? top.current)?.scrollIntoView({ block: 'start' })
      if (target) light(target)
      const start = target ?? top.current?.querySelector<HTMLElement>(BEGINNING)
      const room = start?.closest(PANEL)?.clientHeight ?? Infinity
      shown = start ? firstThatFits(start, room - 2 * MARGIN) : null
      if (!shown) return
      shown.tabIndex = -1
      if (document.activeElement?.matches(PANEL)) shown.focus({ preventScroll: true })
    },
    [id, turn],
  )
  return top
}
