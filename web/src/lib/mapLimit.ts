/** Maps `items` through `fn` with at most `limit` calls in flight; results keep the input order. */
export const mapLimit = async <T, R>(
  items: readonly T[],
  limit: number,
  fn: (item: T) => Promise<R>,
): Promise<R[]> => {
  const out: R[] = []
  const queue = items.map((item, index) => ({ item, index }))
  const worker = async (): Promise<void> => {
    const next = queue.shift()
    if (!next) return
    out[next.index] = await fn(next.item)
    await worker()
  }
  await Promise.all(Array.from({ length: Math.min(limit, items.length) }, worker))
  return out
}
