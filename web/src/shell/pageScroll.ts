export type Thumb = { size: number; at: number }

const SHORTEST = 32

/** Where the thumb of a scrolled region sits on a rail of `rail` pixels, or null when all of the content is on screen. */
export const thumbOf = (seen: number, whole: number, top: number, rail: number): Thumb | null => {
  if (seen <= 0 || rail <= 0 || whole - seen <= 1) return null
  const size = Math.min(rail, Math.max(SHORTEST, Math.round((seen / whole) * rail)))
  const share = Math.min(1, Math.max(0, top / (whole - seen)))
  return { size, at: Math.round(share * (rail - size)) }
}

/** How far the content scrolls when its thumb is dragged by `moved` pixels. */
export const scrollOf = (moved: number, seen: number, whole: number, rail: number, size: number): number =>
  rail - size <= 0 ? 0 : (moved / (rail - size)) * (whole - seen)
