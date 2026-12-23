/** A surface, as far as the place it stands in goes; `data-side` is how much of that place it asks for beside itself. */
export type Standing = {
  closest: (selector: string) => { className: string } | null
  dataset: { side?: string | undefined }
}

/** What surfaces measured last, by the place they stand in: the next one there is drawn right at once and only has to check it. */
export type Rooms<T> = {
  recall: (host: Standing) => T | undefined
  keep: (host: Standing, room: T) => void
}

const placeOf = (host: Standing): string =>
  [host.closest('.panel-frame')?.className, host.dataset.side].join(' ')

export const createRooms = <T>(): Rooms<T> => {
  const known = new Map<string, T>()
  return {
    recall: (host) => known.get(placeOf(host)),
    keep: (host, room) => {
      known.set(placeOf(host), room)
    },
  }
}
