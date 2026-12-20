export type DiffLineKind = 'add' | 'del' | 'ctx' | 'note'

export type DiffLine = {
  kind: DiffLineKind
  text: string
  oldNo: number | null
  newNo: number | null
}

export type DiffHunk = { header: string; lines: DiffLine[] }

const HUNK = /^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@/

/** Parses a unified-diff patch into hunks with the old and new line number of every line; text before the first hunk header is ignored. */
export const parsePatch = (patch: string): DiffHunk[] => {
  const hunks: DiffHunk[] = []
  let current: DiffHunk | null = null
  let oldNo = 0
  let newNo = 0
  const rows = patch.split('\n')
  if (rows.at(-1) === '') rows.pop()
  for (const row of rows) {
    const head = HUNK.exec(row)
    if (head) {
      current = { header: row, lines: [] }
      hunks.push(current)
      oldNo = Number(head[1])
      newNo = Number(head[2])
      continue
    }
    if (!current) continue
    const mark = row[0]
    const text = row.slice(1)
    if (mark === '+') current.lines.push({ kind: 'add', text, oldNo: null, newNo: newNo++ })
    else if (mark === '-') current.lines.push({ kind: 'del', text, oldNo: oldNo++, newNo: null })
    else if (mark === '\\') current.lines.push({ kind: 'note', text: row.slice(2), oldNo: null, newNo: null })
    else current.lines.push({ kind: 'ctx', text, oldNo: oldNo++, newNo: newNo++ })
  }
  return hunks
}

/** Counts the lines each side of a parsed patch touches. */
export const patchCounts = (hunks: DiffHunk[]): { added: number; removed: number } => {
  let added = 0
  let removed = 0
  for (const h of hunks)
    for (const l of h.lines) {
      if (l.kind === 'add') added++
      else if (l.kind === 'del') removed++
    }
  return { added, removed }
}
