let last: Promise<unknown> = Promise.resolve()

/** Sends one change of the settings after the other: the server takes them in the order in which they were made, and the last answer is the newest state. */
export const inTurn = <T>(send: () => Promise<T>): Promise<T> => {
  const mine = last.then(send)
  last = mine.catch(() => {})
  return mine
}
