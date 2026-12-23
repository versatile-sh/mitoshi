/** The pauses before what got no answer is asked for again: a change of the network ends every open request of a page at once. */
export const PAUSES_MS: readonly number[] = [400, 1600]

const rest = (ms: number): Promise<void> => new Promise((done) => void setTimeout(done, ms))

/** Asks, and as long as `isLost` says that no answer came asks again after each of the pauses. */
export const again = async <T>(
  ask: () => Promise<T>,
  isLost: (answer: T) => boolean,
  pauses: readonly number[] = PAUSES_MS,
): Promise<T> => {
  const answer = await ask()
  const [pause, ...later] = pauses
  if (pause === undefined || !isLost(answer)) return answer
  await rest(pause)
  return again(ask, isLost, later)
}
