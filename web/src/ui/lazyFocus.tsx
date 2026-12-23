import { useLayoutEffect } from 'react'

/** What tells an element from the others of the page: its tag, its name, and its number among those that share both. */
export type Slot = { tag: string; name: string; nth: number }

export type Pending = { slot: Slot; click: boolean; detail: number }

export type Armed = 'idle' | 'open' | 'click'

const nameOf = (el: Element): string => el.getAttribute('aria-label') ?? el.textContent ?? ''

const alike = (tag: string, name: string): Element[] =>
  [...document.getElementsByTagName(tag)].filter((el) => nameOf(el) === name)

export const slotOf = (el: Element | null): Slot | null => {
  if (!el || el === document.body) return null
  const tag = el.tagName
  const name = nameOf(el)
  const nth = alike(tag, name).indexOf(el)
  return nth < 0 ? null : { tag, name, nth }
}

const elementAt = ({ tag, name, nth }: Slot): Element | undefined => alike(tag, name)[nth]

/** True while the focus rests on nothing that a person chose: on the page, or on the dialog around the element, which caught it. */
const isAdrift = (next: Element): boolean => document.activeElement?.contains(next) !== false

export const isPopupButton = (el: Element | null | undefined): el is HTMLButtonElement =>
  el instanceof HTMLButtonElement && el.hasAttribute('aria-haspopup')

/** Clicks a button as the hand did that asked for it. `detail` is 0 for a key; a pointer has a higher one and presses the button first, so that the menu lights no item. */
export const clickOn = (button: Element, detail: number): void => {
  const click = { bubbles: true, cancelable: true, detail }
  if (detail > 0)
    for (const type of ['pointerdown', 'pointerup'])
      button.dispatchEvent(new PointerEvent(type, { ...click, pointerType: 'mouse' }))
  button.dispatchEvent(new MouseEvent('click', click))
}

/** Rendered beside a landed lazy trigger: hands the focus the static trigger held to the real one and, in click mode, opens it with a real click.
 * `miss` is called when no button of the page has the name of the static one any more. */
export const Landed = ({ take, miss }: { take: () => Pending | null; miss: (armed: Armed) => void }) => {
  useLayoutEffect(() => {
    const p = take()
    if (!p) return
    const next = elementAt(p.slot)
    if (next instanceof HTMLElement && isAdrift(next) && next.tabIndex >= 0)
      next.focus({ preventScroll: true })
    if (!p.click) return
    if (isPopupButton(next)) clickOn(next, p.detail)
    else miss('open')
  }, [take, miss])
  return null
}
