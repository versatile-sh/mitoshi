type Parts = { base: string; values: string[] }

const MOST_COLUMNS = 8

const NUMBER = /^\d+$/

const partsOf = (name: string): Parts => {
  const at = name.indexOf(' (')
  return at > 0 && name.endsWith(')')
    ? { base: name.slice(0, at), values: name.slice(at + 2, -1).split(', ') }
    : { base: name, values: [] }
}

const pick = (values: readonly string[], columns: readonly number[]): string =>
  columns.map((c) => values[c] ?? '').join(' ')

const choices = (columns: readonly number[]): number[][] =>
  Array.from({ length: 2 ** columns.length - 1 }, (_, i) =>
    columns.filter((_column, bit) => ((i + 1) >> bit) % 2 === 1),
  )

type Choice = { columns: number[]; size: number; words: number; length: number }

const better = (a: Choice, b: Choice): number =>
  a.size - b.size || b.words - a.words || a.length - b.length || 0

const telling = (rows: readonly string[][]): number[] => {
  const width = rows[0]?.length ?? 0
  const differ = Array.from({ length: width }, (_, c) => c)
    .filter((c) => new Set(rows.map((r) => r[c])).size > 1)
    .slice(0, MOST_COLUMNS)
  const alone = choices(differ)
    .filter((columns) => new Set(rows.map((r) => pick(r, columns))).size === rows.length)
    .map((columns) => ({
      columns,
      size: columns.length,
      words: columns.filter((c) => rows.some((r) => !NUMBER.test(r[c] ?? ''))).length,
      length: Math.max(...rows.map((r) => pick(r, columns).length)),
    }))
    .toSorted(better)
  return alone[0]?.columns ?? differ
}

const callerOf = (names: readonly string[]): string => {
  const at = names[0]?.indexOf(' / ') ?? -1
  const caller = at > 0 ? (names[0] ?? '').slice(0, at + 3) : ''
  return caller && names.every((n) => n.startsWith(caller)) ? caller : ''
}

/** The name the jobs of one matrix share, empty when they share none, and for each job only the values that tell it from the others. */
export const legNames = (names: readonly string[]): { shared: string; legs: string[] } => {
  const parts = names.map(partsOf)
  const base = parts[0]?.base ?? ''
  const width = parts[0]?.values.length ?? 0
  if (width > 0 && parts.every((p) => p.base === base && p.values.length === width)) {
    const columns = telling(parts.map((p) => p.values))
    return {
      shared: base,
      legs: parts.map((p, i) => (columns.length > 0 ? pick(p.values, columns) : String(i + 1))),
    }
  }
  const caller = callerOf(names)
  if (caller) return { shared: caller.slice(0, -3), legs: names.map((n) => n.slice(caller.length)) }
  if (parts.every((p) => p.base === base))
    return { shared: base, legs: parts.map((p, i) => p.values.join(' ') || String(i + 1)) }
  return { shared: '', legs: [...names] }
}
