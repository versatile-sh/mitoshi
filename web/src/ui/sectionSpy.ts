/** The segment to highlight: the last section crossing the line under the bar, the last one at the end of the scroll, otherwise the one already shown. */
export const activeSection = (
  order: readonly string[],
  visible: ReadonlySet<string>,
  previous: string | undefined,
  atEnd: boolean,
): string | undefined => {
  if (order.length === 0) return undefined
  if (atEnd) return order[order.length - 1]
  for (let i = order.length - 1; i >= 0; i -= 1) {
    const id = order[i]
    if (id !== undefined && visible.has(id)) return id
  }
  return previous !== undefined && order.includes(previous) ? previous : order[0]
}

/** The root margin that shrinks an observer's root to a one pixel strip right under the sticky bar. */
export const spyMargin = (barBottom: number, rootHeight: number): string => {
  const top = Math.max(0, Math.round(barBottom))
  const bottom = Math.max(0, Math.round(rootHeight - barBottom) - 1)
  return `-${top}px 0px -${bottom}px 0px`
}

export const SCROLL_END_SLACK = 2

export const atScrollEnd = (el: { scrollTop: number; clientHeight: number; scrollHeight: number }): boolean =>
  el.scrollHeight > el.clientHeight + SCROLL_END_SLACK &&
  el.scrollTop + el.clientHeight >= el.scrollHeight - SCROLL_END_SLACK

/** The nearest ancestor that scrolls vertically, or null when only the page does. */
export const scrollParent = (el: Element): HTMLElement | null => {
  for (let node = el.parentElement; node; node = node.parentElement) {
    const overflow = getComputedStyle(node).overflowY
    if (overflow === 'auto' || overflow === 'scroll') return node
  }
  return null
}
