const HEAD = '.cell-head, .stat-head'
const PARTS = `${HEAD}, .stat, [data-chart], .board-grip`

/** What has a menu of its own in the browser, or a thing that this app does not know. */
const OTHERS = 'a[href], [data-context], input, textarea, select, video, audio, [contenteditable]'

const buttonOf = (part: Element): HTMLElement | null =>
  part.matches('.board-grip')
    ? (part.parentElement?.querySelector<HTMLElement>(':scope > .board-edit-tools [aria-haspopup]') ?? null)
    : (part
        .closest('.cell, .stat')
        ?.querySelector<HTMLElement>(`:scope > :is(${HEAD}) > .panel-menu [aria-haspopup]`) ?? null)

/** The button under a press that opens a menu or a list below itself. */
export const openerAt = (from: Element): HTMLElement | null =>
  from.closest<HTMLElement>('.popover-trigger:enabled')

/** The button of the menu that a panel has, for a press on its head, on one of its charts, on a card with a figure or on a panel that is being moved.
 * A finger has to be on the head, for on a chart it reads the values. */
export const menuButton = (from: Element, touch: boolean): HTMLElement | null => {
  const part = from.closest(touch ? HEAD : PARTS)
  if (!part || part.contains(from.closest(OTHERS))) return null
  const button = buttonOf(part)
  return button?.checkVisibility() ? button : null
}
