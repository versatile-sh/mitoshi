/** Holds what arrives and hands it over in one go. */
export type Gather<T> = { add: (item: T) => void; stop: () => void }

/** Hands items to `take` as they come, but at most once every `ms`: the first one at once, and what comes meanwhile together. `stop` hands over what is left. */
export const gather = <T>(ms: number, take: (items: T[]) => void): Gather<T> => {
  let held: T[] = []
  let timer: ReturnType<typeof setTimeout> | null = null
  const hand = () => {
    timer = null
    if (held.length === 0) return
    const items = held
    held = []
    timer = setTimeout(hand, ms)
    take(items)
  }
  return {
    add: (item) => {
      held.push(item)
      if (timer === null) hand()
    },
    stop: () => {
      if (timer !== null) clearTimeout(timer)
      timer = null
      const items = held
      held = []
      if (items.length > 0) take(items)
    },
  }
}
