/** A seconds count as a compact axis label, `90` as `1m 30s`. */
export const tickLabel = (s: number): string => {
  if (s < 60) return `${s}s`
  if (s < 3600) {
    const m = Math.floor(s / 60)
    return s % 60 === 0 ? `${m}m` : `${m}m ${s % 60}s`
  }
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  return m === 0 ? `${h}h` : `${h}h ${m}m`
}
