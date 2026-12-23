const PER_FRAME = 2

const waiting = new Map<object, () => void>()
let held = false
let frame = 0

const catchUp = (): void => {
  frame = 0
  for (const [who, take] of [...waiting].slice(0, PER_FRAME)) {
    waiting.delete(who)
    take()
  }
  if (waiting.size > 0) frame = requestAnimationFrame(catchUp)
}

/** While a border is pulled, readers of a size keep the one they have, so nothing is drawn anew for every move of the pointer. */
export const holdSizes = (): void => {
  held = true
  cancelAnimationFrame(frame)
  frame = 0
}

/** Lets the readers that wait take their newest size, a few in each frame; the hold itself goes on until `letSizesGo`. */
export const settleSizes = (): void => {
  if (frame === 0 && waiting.size > 0) frame = requestAnimationFrame(catchUp)
}

export const letSizesGo = (): void => {
  held = false
  settleSizes()
}

/** Takes a new size now, or puts it off while sizes are held; only the newest one of a reader waits. */
export const takeSize = (who: object, take: () => void): void => {
  if (!held && !waiting.has(who)) {
    take()
    return
  }
  waiting.delete(who)
  waiting.set(who, take)
}

export const forgetSize = (who: object): void => void waiting.delete(who)
