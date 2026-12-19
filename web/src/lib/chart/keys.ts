/** The bar index an arrow, Home or End key moves to from `here` in a chart of `count` bars; null for any other key. */
export const stepTarget = (key: string, here: number, count: number): number | null => {
  if (key === 'ArrowLeft') return Math.max(0, here - 1)
  if (key === 'ArrowRight') return Math.min(count - 1, here + 1)
  if (key === 'Home') return 0
  if (key === 'End') return count - 1
  return null
}

/** A coordinate moved to the centre of its device pixel so a one-pixel line renders sharp. */
export const crisp = (v: number): number => Math.round(v) + 0.5

/** The index of the last bar that has data, or the last bar when none has. */
export const lastIndexWith = (count: number, has: (i: number) => boolean): number => {
  for (let i = count - 1; i >= 0; i--) if (has(i)) return i
  return Math.max(0, count - 1)
}
