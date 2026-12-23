import { useEffect, type RefObject } from 'react'
import { cameBack } from '../app/scroll'

type List = {
  contains: (el: Element | null) => boolean
  querySelector: (selector: string) => Pick<Element, 'scrollIntoView'> | null
}

/** Moves a list to its row with the class `is-open`, unless the reader came `back` to the list or has the focus in it. */
export const showOpenRow = (list: List, focused: Element | null, back: boolean): void => {
  if (back || list.contains(focused)) return
  list.querySelector('.is-open')?.scrollIntoView({ block: 'nearest' })
}

/** Brings the row that is `open` into sight of its list when a link or something outside of the list opened it. A press in the list moves nothing, and on the way back the list stays where it was left. Leave `open` out while nobody asked for a row. */
export const useOpenRow = (list: RefObject<HTMLElement | null>, open: string | null | undefined): void => {
  useEffect(
    function bringIntoSight() {
      if (open && list.current) showOpenRow(list.current, document.activeElement, cameBack())
    },
    [list, open],
  )
}
