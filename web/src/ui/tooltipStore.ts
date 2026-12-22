export const OPEN_DELAY_MS = 600
export const CLOSE_DELAY_MS = 100

let openId: string | null = null
let pendingId: string | null = null
let openTimer: ReturnType<typeof setTimeout> | undefined
let closeTimer: ReturnType<typeof setTimeout> | undefined
const listeners = new Set<() => void>()

const emit = () => {
  for (const l of listeners) l()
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
  pendingId = null
  if (openId === null) removeEventListener('pointerdown', dismiss, true)
}

const set = (id: string | null) => {
  if (openId === id) return
  if (openId === null) arm()
  if (id === null) disarm()
  openId = id
  emit()
}

/** Subscribes to open/close changes; the store keeps one open tooltip for the whole page. */
export const subscribeTooltip = (cb: () => void): (() => void) => {
  listeners.add(cb)
  return () => {
    listeners.delete(cb)
  }
}

/** Whether the tooltip with this id is the one currently shown. */
export const isTooltipOpen = (id: string): boolean => openId === id

/** Schedules the tooltip to open after the open delay, cancelling a pending close; a press in between calls it off. */
export const requestOpen = (id: string): void => {
  clearTimeout(closeTimer)
  if (openId === id) return
  if (pendingId === id) return
  clearTimeout(openTimer)
  pendingId = id
  addEventListener('pointerdown', dismiss, true)
  openTimer = setTimeout(() => {
    pendingId = null
    set(id)
  }, OPEN_DELAY_MS)
}

/** Schedules the tooltip to close after the close delay, or cancels its pending open. */
export const requestClose = (id: string): void => {
  if (pendingId === id) forget()
  if (openId !== id) return
  clearTimeout(closeTimer)
  closeTimer = setTimeout(() => {
    if (openId === id) set(null)
  }, CLOSE_DELAY_MS)
}

/** Closes whatever is open and drops any pending open at once. */
export function closeNow(): void {
  clearTimeout(closeTimer)
  forget()
  set(null)
}
