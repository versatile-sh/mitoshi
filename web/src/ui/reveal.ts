type Boxed<S extends 'left' | 'top', E extends 'right' | 'bottom'> = {
  getBoundingClientRect: () => { [K in S | E]: number }
}
type Wide = Boxed<'left', 'right'>
type Tall = Boxed<'top', 'bottom'>

/** Scrolls a horizontal strip, and nothing around it, until the item is fully inside it. */
export const revealInline = (strip: Wide & { scrollLeft: number }, item: Wide): void => {
  const s = strip.getBoundingClientRect()
  const i = item.getBoundingClientRect()
  if (i.left < s.left) strip.scrollLeft -= s.left - i.left
  else if (i.right > s.right) strip.scrollLeft += i.right - s.right
}

/** Scrolls a list, and nothing around it, until an item that is out of view stands in the middle of it. */
export const revealBlock = (list: Tall & { scrollTop: number }, item: Tall): void => {
  const l = list.getBoundingClientRect()
  const i = item.getBoundingClientRect()
  if (i.top >= l.top && i.bottom <= l.bottom) return
  list.scrollTop += (i.top + i.bottom - l.top - l.bottom) / 2
}
