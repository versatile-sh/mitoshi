/** Reads `map[key]` only when `key` is an own property, so `constructor` and `__proto__` miss. */
export const own = <T>(map: Readonly<Record<string, T>>, key: string): T | undefined =>
  Object.hasOwn(map, key) ? map[key] : undefined
