export type Size = { width: number; height: number }

/** A window on a picture, in the pixels of its file. */
export type Cut = Size & { x: number; y: number }

export type Parts = { expected: Cut; diff: Cut; actual: Cut }

const USUAL_SHAPE = 1.2

const holds = (part: Size, baseline: Size | null): boolean =>
  Number.isInteger(part.width) &&
  Number.isInteger(part.height) &&
  (baseline === null || (part.width >= baseline.width && part.height >= baseline.height))

const oddness = (part: Size, baseline: Size | null): number =>
  baseline === null
    ? Math.abs(Math.log(part.width / part.height / USUAL_SHAPE))
    : part.width * part.height - baseline.width * baseline.height

/** The baseline, the difference and the received picture inside one file, in that order beside or below each other. Null when no third of the file can hold the baseline, or no third is whole. */
export const partsOf = (file: Size, baseline: Size | null): Parts | null => {
  const beside = { width: file.width / 3, height: file.height }
  const below = { width: file.width, height: file.height / 3 }
  const [part] = [beside, below]
    .filter((p) => holds(p, baseline))
    .toSorted((a, b) => oddness(a, baseline) - oddness(b, baseline))
  if (!part) return null
  const at = (n: number): Cut => ({
    ...part,
    x: part === beside ? n * part.width : 0,
    y: part === below ? n * part.height : 0,
  })
  return { expected: at(0), diff: at(1), actual: at(2) }
}

/** The windows that lay two pictures of different sizes over each other pixel for pixel, or null when one size does for both. */
export const sameScale = (a: Size, b: Size): Cut | null =>
  a.width === b.width && a.height === b.height
    ? null
    : { x: 0, y: 0, width: Math.max(a.width, b.width), height: Math.max(a.height, b.height) }
