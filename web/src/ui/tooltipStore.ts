import type { ReactNode } from 'react'

export type TooltipPlacement = 'above' | 'below' | 'right'
export type TooltipAlign = 'start' | 'center' | 'end'

export type TipWords = {
  title: ReactNode
  description: ReactNode
  placement: TooltipPlacement
  align: TooltipAlign
}

/** One tooltip of the page and what it says now; nothing while it is switched off. */
export type TipKey = { current: TipWords | null }

export type TipSpot = { x: number; y: number }

type Box = { left: number; right: number; top: number; bottom: number; width: number; height: number }

/** What a tooltip stands beside. */
export type TipPlace = { getBoundingClientRect: () => Box }

/** The tooltip on screen; `turn` tells two openings of the same one apart. */
export type OpenTip = { key: TipKey; at: TipPlace; spot: TipSpot; words: TipWords; turn: number }

export const OPEN_DELAY_MS = 600
export const CLOSE_DELAY_MS = 100
const GAP = 8

let open: OpenTip | null = null
let pending: { key: TipKey; at: TipPlace } | null = null
let turns = 0
let openTimer: ReturnType<typeof setTimeout> | undefined
let closeTimer: ReturnType<typeof setTimeout> | undefined
const listeners = new Set<() => void>()

const spotOf = (el: TipPlace, { placement, align }: TipWords): TipSpot => {
  const r = el.getBoundingClientRect()
  if (placement === 'right') return { x: r.right + GAP, y: r.top + r.height / 2 }
  const x = align === 'start' ? r.left : align === 'end' ? r.right : r.left + r.width / 2
  return { x, y: placement === 'above' ? r.top - GAP : r.bottom + GAP }
}

const dismiss = () => closeNow()

const arm = () => {
  addEventListener('scroll', dismiss, true)
  addEventListener('resize', dismiss)
  addEventListener('keydown', dismiss)
  addEventListener('pointerdown', dismiss, true)
}

const disarm = () => {
  removeEventListener('scroll', dismiss, true)
  removeEventListener('resize', dismiss)
  removeEventListener('keydown', dismiss)
  removeEventListener('pointerdown', dismiss, true)
}

const forget = () => {
  clearTimeout(openTimer)
  pending = null
  if (open === null) removeEventListener('pointerdown', dismiss, true)
}

const set = (next: OpenTip | null) => {
  if (open === next) return
  if (open === null) arm()
  if (next === null) disarm()
  open = next
  for (const l of listeners) l()
}

const show = (key: TipKey, at: TipPlace, turn: number) => {
  const words = key.current
  if (words === null) closeNow()
  else set({ key, at, words, spot: spotOf(at, words), turn })
}

/** Subscribes to what the page's one tooltip shows. */
export const subscribeTooltip = (cb: () => void): (() => void) => {
  listeners.add(cb)
  return () => {
    listeners.delete(cb)
  }
}

/** The tooltip on screen, if there is one. */
export const openTooltip = (): OpenTip | null => open

/** Schedules the tooltip of an element to open after the open delay, cancelling a pending close; a press in between calls it off. One that is open goes to the new place at once. */
export const requestOpen = (key: TipKey, at: TipPlace): void => {
  clearTimeout(closeTimer)
  if (open?.key === key) {
    show(key, at, open.turn)
    return
  }
  if (pending?.key === key) {
    pending.at = at
    return
  }
  clearTimeout(openTimer)
  const next = { key, at }
  pending = next
  addEventListener('pointerdown', dismiss, true)
  openTimer = setTimeout(() => {
    pending = null
    turns += 1
    show(key, next.at, turns)
  }, OPEN_DELAY_MS)
}

/** Schedules the tooltip to close after the close delay, or cancels its pending open. */
export const requestClose = (key: TipKey): void => {
  if (pending?.key === key) forget()
  if (open?.key !== key) return
  clearTimeout(closeTimer)
  closeTimer = setTimeout(() => {
    if (open?.key === key) set(null)
  }, CLOSE_DELAY_MS)
}

/** Says what a tooltip reads now: one that is open follows, and closes when it has nothing more to say. */
export const sayTooltip = (key: TipKey, words: TipWords | null): void => {
  key.current = words
  if (open?.key !== key) return
  const was = open.words
  if (words === null) set(null)
  else if (was.title !== words.title || was.description !== words.description) set({ ...open, words })
}

/** Closes whatever is open and drops any pending open at once. */
export function closeNow(): void {
  clearTimeout(closeTimer)
  forget()
  set(null)
}
