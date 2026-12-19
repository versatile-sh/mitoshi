import { formatCount, linesLabel } from './derive'
import type { LogLine } from './types'

export type ExportFormat = 'ndjson' | 'txt'

const mime: Record<ExportFormat, string> = { ndjson: 'application/x-ndjson', txt: 'text/plain' }

/** One JSON object per line, newline terminated. */
export const toNdjson = (lines: LogLine[]): string => lines.map((l) => `${JSON.stringify(l)}\n`).join('')

/** One readable entry per line; the further lines of a multi-line entry are indented. */
export const toText = (lines: LogLine[]): string =>
  lines
    .map((l) => {
      const [head = '', ...rest] = l.text.split('\n')
      const where = `${l.repo} ${l.workflow}#${l.run_id} ${l.job} / ${l.step}`
      return (
        [`${l.t} ${l.level.toUpperCase().padEnd(5)} ${where}: ${head}`, ...rest.map((r) => `    ${r}`)].join(
          '\n',
        ) + '\n'
      )
    })
    .join('')

/** The query as a short, file-safe slug; an empty query is "all". */
export const querySlug = (query: string): string =>
  query
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 40)
    .replace(/-+$/, '') || 'all'

/** `mitoshi-logs-<query-slug>-<iso>.<ext>`, the time written without colons so every system accepts it. */
export const exportName = (query: string, format: ExportFormat, now: number): string =>
  `mitoshi-logs-${querySlug(query)}-${new Date(now).toISOString().slice(0, 19).replace(/:/g, '-')}Z.${format}`

/** What an export holds: every loaded line, which may be fewer than the lines that match. */
export const exportNote = (loaded: number, total: number): string =>
  total > loaded
    ? `Exports ${formatCount(loaded)} of ${linesLabel(total)} that match; the rest are not loaded.`
    : `Exports all ${linesLabel(loaded)}.`

/** Saves `lines` in the browser as a file in the given format. */
export const saveLines = (lines: LogLine[], format: ExportFormat, query: string, now: number): void => {
  const body = format === 'ndjson' ? toNdjson(lines) : toText(lines)
  const url = URL.createObjectURL(new Blob([body], { type: `${mime[format]};charset=utf-8` }))
  const a = document.createElement('a')
  a.href = url
  a.download = exportName(query, format, now)
  document.body.append(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}
