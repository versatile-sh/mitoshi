type Ask<O extends object, A extends readonly unknown[], R> = (of: O, ...args: A) => R

/** The same function with its last few answers about each object kept, so that the parts of a page with one question work it out once. `keyOf` says in words what else the answer depends on. */
export const remembered = <O extends object, A extends readonly unknown[], R>(
  work: Ask<O, A, R>,
  keyOf: (...args: A) => string,
  most = 8,
): Ask<O, A, R> => {
  const kept = new WeakMap<O, Map<string, { answer: R }>>()
  return (of, ...args) => {
    const answers = kept.get(of) ?? new Map<string, { answer: R }>()
    kept.set(of, answers)
    const key = keyOf(...args)
    const known = answers.get(key)
    if (known) return known.answer
    const answer = work(of, ...args)
    answers.set(key, { answer })
    const [oldest] = answers.keys()
    if (answers.size > most && oldest !== undefined) answers.delete(oldest)
    return answer
  }
}
