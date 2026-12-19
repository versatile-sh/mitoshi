export type RowFinding = { file: string; line: number; tag: string; links: number }

export type RowAllow = { file: string; match: string; reason: string }

export const rowRule =
  'a keyed table row or list item holds an in-app link and none of them is a stretched link (`row-link`): only the link text is a click target, not the row'

const OPEN = /<(tr|li)\b[^>]*\bkey=/g
const LINK = /<(?:ClipLink|RouteLink)\b/g

const closeOf = (source: string, from: number, tag: string): number => {
  const open = new RegExp(`<${tag}\\b`, 'g')
  const close = new RegExp(`</${tag}>`, 'g')
  let depth = 1
  let at = from
  for (;;) {
    open.lastIndex = at
    close.lastIndex = at
    const o = open.exec(source)
    const c = close.exec(source)
    if (!c) return source.length
    if (o && o.index < c.index) {
      depth += 1
      at = o.index + 1
    } else {
      depth -= 1
      at = c.index + c[0].length
      if (depth === 0) return at
    }
  }
}

const lineOf = (source: string, index: number): number => source.slice(0, index).split('\n').length

/** Finds the keyed rows (`<tr key=…>`, `<li key=…>`) that hold an in-app link and no `row-link`, so the row has no whole-row click target. */
export const scanRows = (file: string, source: string): RowFinding[] => {
  const found: RowFinding[] = []
  for (const m of source.matchAll(OPEN)) {
    const tag = m[1] ?? 'tr'
    const start = m.index ?? 0
    const end = closeOf(source, start + m[0].length, tag)
    const block = source.slice(start, end)
    const links = block.match(LINK)?.length ?? 0
    if (links > 0 && !block.includes('row-link'))
      found.push({ file, line: lineOf(source, start), tag, links })
  }
  return found
}

/** Splits the findings into those still to fix and the allowlist entries that no longer match a row. */
export const judgeRows = (
  findings: RowFinding[],
  sources: ReadonlyMap<string, string>,
  allow: readonly RowAllow[],
): { violations: RowFinding[]; stale: RowAllow[]; invalid: RowAllow[] } => {
  const used = new Set<RowAllow>()
  const violations = findings.filter((f) => {
    const lines = (sources.get(f.file) ?? '').split('\n')
    const row = lines.slice(f.line - 1, f.line + 3).join('\n')
    const hit = allow.find((a) => a.file === f.file && row.includes(a.match))
    if (hit) used.add(hit)
    return !hit
  })
  return {
    violations,
    stale: allow.filter((a) => !used.has(a)),
    invalid: allow.filter((a) => a.reason.trim().length < 20),
  }
}
