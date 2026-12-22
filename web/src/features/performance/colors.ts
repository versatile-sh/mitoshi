const SLOTS = 8

/** A colour for each name out of the chart palette, by its place in the alphabet, so a name keeps its colour whatever its rank; the rest of a list is grey. */
export const colorsOf = (names: readonly string[]): ReadonlyMap<string, string> =>
  new Map(
    [...new Set(names)]
      .toSorted((a, b) => a.localeCompare(b))
      .map((n, i) => [n, `var(--viz-${(i % SLOTS) + 1})`]),
  )

export const REST_COLOR = 'var(--muted)'
