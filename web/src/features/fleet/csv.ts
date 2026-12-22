/** One value of a CSV row; nothing known is an empty cell. */
export type CsvValue = string | number | null | undefined

/** A named column and how it reads a row. */
export type CsvColumn<T> = readonly [name: string, read: (row: T) => CsvValue]

const RISKY = /^[=+\-@\t\r\n]/

const cell = (v: CsvValue): string => {
  if (v === null || v === undefined) return ''
  if (typeof v === 'number') return Number.isFinite(v) ? String(v) : ''
  const safe = RISKY.test(v) ? `'${v}` : v
  return /[",\r\n]/.test(safe) ? `"${safe.replaceAll('"', '""')}"` : safe
}

/** Rows as CSV with a head; a text that a spreadsheet would run as a formula gets an apostrophe, as the files of the server do. */
export const csvOf = <T>(columns: readonly CsvColumn<T>[], rows: readonly T[]): string =>
  [columns.map(([name]) => cell(name)), ...rows.map((r) => columns.map(([, read]) => cell(read(r))))]
    .map((cells) => `${cells.join(',')}\r\n`)
    .join('')

/** Saves a text in the browser as a CSV file. */
export const saveCsv = (name: string, text: string): void => {
  const url = URL.createObjectURL(new Blob([text], { type: 'text/csv;charset=utf-8' }))
  const a = document.createElement('a')
  a.href = url
  a.download = name
  document.body.append(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}
