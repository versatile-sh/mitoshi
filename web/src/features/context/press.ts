import { onPlace, place } from '../../app/address'
import type { ContextMenuPlace } from '../../ui'
import { clickOn } from '../../ui/lazyFocus'
import { pressPoint } from '../../ui/pressPoint'
import { closeNow } from '../../ui/tooltipStore'
import { summoned } from './asked'
import { menuButton, openerAt } from './panel'
import { byKeyboard, findThing, isOn, type Found } from './target'

const HOLD_MS = 500
const STILL_PX = 10
const MENU = '[role="menu"]'

type Hands = {
  open: (found: Found<Element>, spot: ContextMenuPlace) => void
  leave: () => void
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

const openHere = (target: Element, at: ContextMenuPlace['at']): boolean => {
  const opener = openerAt(target)
  const button = opener ?? menuButton(target, at?.touch ?? false)
  if (!button) return false
  closeNow()
  pressPoint.set(opener ? null : at)
  clickOn(button, at ? 1 : 0)
  return true
}

/** Listens to the right button, the menu key and a long press on the whole page, and to a menu that was asked for before, and says which thing they are on.
 * Where nothing is found, a button opens what it has below it and a panel the menu it has. The browser keeps its own with Shift, on selected text, in a field and everywhere else. Returns how to stop. */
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
    if (selected) return
    const at = { x, y, touch: true }
    const found = findThing(target, place())
    if (found) open(found, { at, from: found.at, ...fieldOf(found.at) })
    held = found !== null || openHere(target, at)
  }

  const onDown = (e: PointerEvent): void => {
    if (!e.isTrusted) return
    const touch = e.pointerType === 'touch'
    release()
    held = false
    pressPoint.set(null)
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
    const on = !browsers && target instanceof Element ? target : null
    const found = on && findThing(on, place())
    const at = keyboard ? null : { x: e.clientX, y: e.clientY, touch: type === 'touch' }
    if (!found) {
      leave()
      if (on && openHere(on, at)) e.preventDefault()
      return
    }
    e.preventDefault()
    open(found, { at, from: keyboard && target instanceof Element ? target : found.at, ...fieldOf(found.at) })
  }

  const onSummon = (): void => {
    const wanted = summoned.get()
    if (!wanted) return
    summoned.set(null)
    const found = wanted.at.isConnected ? findThing(wanted.at, place()) : null
    if (found) open(found, { at: null, from: found.at, back: wanted.back })
  }

  const onClick = (e: MouseEvent): void => {
    if (!held || !e.isTrusted) return
    held = false
    e.preventDefault()
    e.stopPropagation()
  }

  addEventListener('pointerdown', onDown, true)
  addEventListener('pointermove', onMove, { capture: true, passive: true })
  addEventListener('pointerup', release, true)
  addEventListener('pointercancel', release, true)
  addEventListener('contextmenu', onMenu)
  addEventListener('click', onClick, true)
  const unhear = summoned.subscribe(onSummon)
  onSummon()
  return () => {
    release()
    unhear()
    removeEventListener('pointerdown', onDown, true)
    removeEventListener('pointermove', onMove, true)
    removeEventListener('pointerup', release, true)
    removeEventListener('pointercancel', release, true)
    removeEventListener('contextmenu', onMenu)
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
  const unhear = onPlace(leave)
  addEventListener('resize', leave)
  addEventListener('wheel', outside, { passive: true })
  addEventListener('touchstart', onTouch, { passive: true })
  addEventListener('touchmove', onDrag, { passive: true })
  addEventListener('pointerdown', onPress)
  return () => {
    unhear()
    removeEventListener('resize', leave)
    removeEventListener('wheel', outside)
    removeEventListener('touchstart', onTouch)
    removeEventListener('touchmove', onDrag)
    removeEventListener('pointerdown', onPress)
  }
}
