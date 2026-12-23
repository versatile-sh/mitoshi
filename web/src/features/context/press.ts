import type { ContextMenuPlace } from '../../ui'
import { byKeyboard, findThing, isOn, type Found } from './target'

const HOLD_MS = 500
const STILL_PX = 10
const MENU = '[role="menu"]'
const SUMMON = 'mitoshi:menu'

type Hands = {
  open: (found: Found<Element>, place: ContextMenuPlace) => void
  leave: () => void
}

/** Opens the menu of what an element leads to, as the right button would, hung from that element; `back` gets the focus once it closes. */
export const summonMenu = (at: Element, back: Element): void => {
  at.dispatchEvent(new CustomEvent(SUMMON, { bubbles: true, detail: back }))
}

/** The field that steers a list of results: it keeps the focus while the menu of one of them is open. */
const fieldOf = (at: Element): { back: Element } | null => {
  const field = at.closest('[role="listbox"]') ? document.activeElement : null
  return field?.getAttribute('role') === 'combobox' ? { back: field } : null
}

const inMenu = (target: EventTarget | null): boolean =>
  target instanceof Element && target.closest(MENU) !== null

const isSelected = (target: EventTarget | null, x: number, y: number): boolean => {
  const selection = getSelection()
  if (!selection || selection.isCollapsed || !(target instanceof Node)) return false
  return selection.containsNode(target, true) && isOn(selection.getRangeAt(0).getClientRects(), x, y)
}

const kindOf = (e: MouseEvent): string => ('pointerType' in e ? String(e.pointerType) : '')

/** Listens to the right button, the menu key and a long press on the whole page and says which thing they are on.
 * The browser keeps its own menu with Shift, on selected text, in a field and where nothing is found. Returns how to stop. */
export const listenForMenus = ({ open, leave }: Hands): (() => void) => {
  let selected = false
  let held = false
  let from: { x: number; y: number } | null = null
  let timer: ReturnType<typeof setTimeout> | undefined

  const release = (): void => {
    clearTimeout(timer)
    from = null
  }

  const hold = (target: Element, x: number, y: number) => (): void => {
    release()
    const found = selected ? null : findThing(target, location.hash)
    if (!found) return
    held = true
    open(found, { at: { x, y, touch: true }, from: found.at, ...fieldOf(found.at) })
  }

  const onDown = (e: PointerEvent): void => {
    const touch = e.pointerType === 'touch'
    release()
    held = false
    selected = (touch || e.button === 2 || e.ctrlKey) && isSelected(e.target, e.clientX, e.clientY)
    if (!touch || !e.isPrimary || !(e.target instanceof Element) || inMenu(e.target)) return
    from = { x: e.clientX, y: e.clientY }
    timer = setTimeout(hold(e.target, e.clientX, e.clientY), HOLD_MS)
  }

  const onMove = (e: PointerEvent): void => {
    if (from && Math.hypot(e.clientX - from.x, e.clientY - from.y) > STILL_PX) release()
  }

  const onMenu = (e: MouseEvent): void => {
    release()
    if (held || inMenu(e.target)) {
      e.preventDefault()
      return
    }
    if (e.defaultPrevented) return
    const type = kindOf(e)
    const keyboard = byKeyboard({ button: e.button, ctrlKey: e.ctrlKey, pointerType: type })
    const target = keyboard ? document.activeElement : e.target
    const browsers = !keyboard && (e.shiftKey || selected)
    const found = !browsers && target instanceof Element ? findThing(target, location.hash) : null
    if (!found) {
      leave()
      return
    }
    e.preventDefault()
    const at = keyboard ? null : { x: e.clientX, y: e.clientY, touch: type === 'touch' }
    open(found, { at, from: keyboard && target instanceof Element ? target : found.at, ...fieldOf(found.at) })
  }

  const onSummon = (e: Event): void => {
    const found = e.target instanceof Element ? findThing(e.target, location.hash) : null
    if (!found) return
    const back = e instanceof CustomEvent && e.detail instanceof Element ? { back: e.detail } : {}
    open(found, { at: null, from: found.at, ...back })
  }

  const onClick = (e: MouseEvent): void => {
    if (!held) return
    held = false
    e.preventDefault()
    e.stopPropagation()
  }

  addEventListener('pointerdown', onDown, true)
  addEventListener('pointermove', onMove, { capture: true, passive: true })
  addEventListener('pointerup', release, true)
  addEventListener('pointercancel', release, true)
  addEventListener('contextmenu', onMenu)
  addEventListener(SUMMON, onSummon)
  addEventListener('click', onClick, true)
  return () => {
    release()
    removeEventListener('pointerdown', onDown, true)
    removeEventListener('pointermove', onMove, true)
    removeEventListener('pointerup', release, true)
    removeEventListener('pointercancel', release, true)
    removeEventListener('contextmenu', onMenu)
    removeEventListener(SUMMON, onSummon)
    removeEventListener('click', onClick, true)
  }
}

/** Calls `leave` once the page moves under an open menu: it is resized, scrolled by hand or another one comes. Returns how to stop.
 * A tap is left to the menu, which closes and keeps it from the link under it. */
export const listenForLeaving = (leave: () => void): (() => void) => {
  let touched = false
  const outside = (e: Event): void => {
    if (!inMenu(e.target)) leave()
  }
  const onTouch = (): void => {
    touched = true
  }
  const onDrag = (e: Event): void => {
    if (touched) outside(e)
  }
  const onPress = (e: PointerEvent): void => {
    if (e.pointerType !== 'touch') outside(e)
  }
  addEventListener('resize', leave)
  addEventListener('hashchange', leave)
  addEventListener('wheel', outside, { passive: true })
  addEventListener('touchstart', onTouch, { passive: true })
  addEventListener('touchmove', onDrag, { passive: true })
  addEventListener('pointerdown', onPress)
  return () => {
    removeEventListener('resize', leave)
    removeEventListener('hashchange', leave)
    removeEventListener('wheel', outside)
    removeEventListener('touchstart', onTouch)
    removeEventListener('touchmove', onDrag)
    removeEventListener('pointerdown', onPress)
  }
}
