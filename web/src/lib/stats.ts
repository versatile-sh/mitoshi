export const sum = (xs: readonly number[]): number => xs.reduce((n, x) => n + x, 0)

/** Arithmetic mean; 0 for an empty list. */
export const mean = (xs: readonly number[]): number => (xs.length === 0 ? 0 : sum(xs) / xs.length)

/** Nearest-rank percentile of a list in ascending order; null when it is empty. */
export const percentile = (sorted: readonly number[], p: number): number | null => {
  if (sorted.length === 0) return null
  const rank = Math.max(1, Math.ceil((p / 100) * sorted.length))
  return sorted[Math.min(sorted.length, rank) - 1] ?? null
}

/** Lower median of any list; 0 for an empty list. */
export const median = (xs: readonly number[]): number => {
  const s = xs.toSorted((a, b) => a - b)
  return s[Math.floor((s.length - 1) / 2)] ?? 0
}

export const clamp = (v: number, lo: number, hi: number): number => Math.min(hi, Math.max(lo, v))
