import { isInstant } from './chartKit'
import type { ChartCell, ChartColumn, ChartSource } from './source'

const UNIT: Record<ChartColumn['kind'], string> = {
  text: '',
  count: '',
  time: ' (UTC)',
  seconds: ' (s)',
  percent: ' (%)',
  usd: ' (USD)',
}

/** A text a spreadsheet would run as a formula starts with an apostrophe, as in the files the server writes. */
const asText = (v: string): string => (/^[=+\-@\t\r\n]/.test(v) ? `'${v}` : v)

const quoted = (v: string): string => (/[",\r\n]/.test(v) ? `"${v.replaceAll('"', '""')}"` : v)

const raw = ({ kind }: ChartColumn, v: ChartCell | undefined): string => {
  if (typeof v === 'string') return asText(v)
  if (typeof v !== 'number' || !Number.isFinite(v)) return ''
  if (kind === 'time') return isInstant(v) ? new Date(v).toISOString() : ''
  return String(Number(v.toFixed(6)))
}

const line = (cells: string[]): string => `${cells.map(quoted).join(',')}\r\n`

const block = ({ columns, rows }: ChartSource): string =>
  line(columns.map((c) => asText(`${c.label}${UNIT[c.kind]}`))) +
  rows.map((row) => line(columns.map((c, i) => raw(c, row[i])))).join('')

/** The data of the charts of a panel as comma-separated values: numbers without a unit, which the header names, and times in UTC. More than one chart gives one block each, under its name. */
export const csvOf = (charts: readonly ChartSource[]): string =>
  charts.length === 1
    ? charts.map(block).join('')
    : charts.map((c) => line([asText(c.label)]) + block(c)).join('\r\n')
