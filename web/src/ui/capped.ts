export const LIST_ROWS = 6

/** Splits a list into the rows a panel shows and the count it leaves out; the count is what decides whether the panel offers `seeAll`. */
export const capped = <T>(items: readonly T[], limit: number = LIST_ROWS): { rows: T[]; hidden: number } => {
  const keep = Math.max(0, Math.floor(limit))
  return { rows: items.slice(0, keep), hidden: Math.max(0, items.length - keep) }
}
