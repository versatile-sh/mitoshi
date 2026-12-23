type Wide = { getBoundingClientRect: () => { left: number; right: number } }

/** Scrolls a horizontal strip, and nothing around it, until the item is fully inside it and clear of the last `faded` pixels, where a strip that goes on fades. */
export const revealInline = (strip: Wide & { scrollLeft: number }, item: Wide, faded = 0): void => {
  const s = strip.getBoundingClientRect()
  const i = item.getBoundingClientRect()
  const hidden = i.right - (s.right - faded)
  if (i.left < s.left) strip.scrollLeft -= s.left - i.left
  else if (hidden > 0) strip.scrollLeft += Math.min(hidden, i.left - s.left)
}
