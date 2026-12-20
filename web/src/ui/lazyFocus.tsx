import { useLayoutEffect } from 'react'

export type Slot = number[]

export type Pending = { slot: Slot; click: boolean }

export type Armed = 'idle' | 'closed' | 'open' | 'click'

export const slotOf = (el: Element | null): Slot | null => {
  const path: Slot = []
  for (let node = el; node && node !== document.body; node = node.parentElement) {
    const parent = node.parentElement
    if (!parent) return null
    path.unshift(Array.prototype.indexOf.call(parent.children, node))
  }
  return path.length > 0 ? path : null
}

const elementAt = (slot: Slot): Element | undefined =>
  slot.reduce<Element | undefined>((el, i) => el?.children[i], document.body)

export const isPopupButton = (el: Element | null | undefined): el is HTMLButtonElement =>
  el instanceof HTMLButtonElement && el.hasAttribute('aria-haspopup')

/** Rendered beside a landed lazy trigger: hands the focus the static trigger held to the real one and, in click mode, opens it with a real click. */
export const Landed = ({ take, miss }: { take: () => Pending | null; miss: (armed: Armed) => void }) => {
  useLayoutEffect(() => {
    const p = take()
    if (!p) return
    const next = elementAt(p.slot)
    if (next instanceof HTMLElement && document.activeElement === document.body && next.tabIndex >= 0)
      next.focus({ preventScroll: true })
    if (!p.click) return
    if (isPopupButton(next)) next.click()
    else miss('open')
  }, [take, miss])
  return null
}
