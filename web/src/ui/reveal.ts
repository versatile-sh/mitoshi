type Boxed = { getBoundingClientRect: () => { left: number; right: number } }

/** Scrolls a horizontal strip, and nothing around it, until the item is fully inside it. */
export const revealInline = (strip: Boxed & { scrollLeft: number }, item: Boxed): void => {
  const s = strip.getBoundingClientRect()
  const i = item.getBoundingClientRect()
  if (i.left < s.left) strip.scrollLeft -= s.left - i.left
  else if (i.right > s.right) strip.scrollLeft += i.right - s.right
}
