export const fields = ['repo', 'workflow', 'job', 'step', 'level', 'run'] as const
export type Field = (typeof fields)[number]

export type Term = { field: Field | null; value: string; negate: boolean }

const isField = (v: string): v is Field => fields.some((f) => f === v)

const TOKEN = /\s*(-?)(?:([A-Za-z_]+):)?(?:"([^"]*)"|(\S+))/gy

/** Splits a query into field filters (`job:build`, `-level:info`, `step:"Run tests"`) and free text terms. */
export const parseQuery = (query: string): Term[] => {
  const terms: Term[] = []
  for (const m of query.matchAll(TOKEN)) {
    const negate = m[1] === '-'
    const name = m[2]?.toLowerCase()
    const quoted = m[3]
    const bare = m[4]
    const value = quoted ?? bare ?? ''
    if (value === '') continue
    if (name !== undefined && isField(name)) terms.push({ field: name, value, negate })
    else if (name !== undefined)
      terms.push({ field: null, value: `${name}:${quoted === undefined ? value : `"${value}"`}`, negate })
    else terms.push({ field: null, value, negate })
  }
  return terms
}

const needsQuotes = (v: string): boolean => /[\s"]/.test(v)

const quote = (v: string): string => (needsQuotes(v) ? `"${v.replaceAll('"', '')}"` : v)

export const stringifyTerm = (t: Term): string =>
  `${t.negate ? '-' : ''}${t.field === null ? '' : `${t.field}:`}${quote(t.value)}`

export const stringifyQuery = (terms: Term[]): string => terms.map(stringifyTerm).join(' ')

const same = (a: Term, field: Field, value: string, negate: boolean): boolean =>
  a.field === field && a.negate === negate && a.value.toLowerCase() === value.toLowerCase()

export const hasTerm = (query: string, field: Field, value: string, negate = false): boolean =>
  parseQuery(query).some((t) => same(t, field, value, negate))

/** The values a query asks of a field. */
export const valuesOf = (query: string, field: Field): string[] =>
  parseQuery(query).flatMap((t) => (t.field === field && !t.negate ? [t.value] : []))

/** Adds `field:value` to the query, or removes it when it is already there. */
export const toggleTerm = (query: string, field: Field, value: string, negate = false): string => {
  const terms = parseQuery(query)
  const kept = terms.filter((t) => !same(t, field, value, negate))
  return stringifyQuery(kept.length === terms.length ? [...terms, { field, value, negate }] : kept)
}
