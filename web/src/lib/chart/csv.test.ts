import { describe, expect, it } from 'vite-plus/test'
import { csvOf } from './csv'
import type { ChartSource } from './source'

const T0 = Date.parse('2026-01-01T00:00:00Z')

const source = (over: Partial<ChartSource> = {}): ChartSource => ({
  label: 'Run duration',
  columns: [
    { label: 'From', kind: 'time' },
    { label: 'Median', kind: 'seconds' },
    { label: 'Events', kind: 'text' },
  ],
  rows: [[T0, 12.5, 'deploy']],
  ...over,
})

const oneText = (text: string): string =>
  csvOf([source({ columns: [{ label: 'Name', kind: 'text' }], rows: [[text]] })]).split('\r\n')[1] ?? ''

describe('csvOf', () => {
  it('names the unit in the header, so every number stays a number', () => {
    expect(csvOf([source()])).toBe('From (UTC),Median (s),Events\r\n2026-01-01T00:00:00.000Z,12.5,deploy\r\n')
  })

  it('leaves a cell empty where nothing was measured', () => {
    expect(csvOf([source({ rows: [[T0, null, null]] })])).toContain('2026-01-01T00:00:00.000Z,,\r\n')
    expect(csvOf([source({ rows: [[Number.NaN, Number.POSITIVE_INFINITY, '']] })])).toContain('\r\n,,\r\n')
  })

  it('writes a number without the noise of its fraction', () => {
    expect(csvOf([source({ rows: [[T0, 0.1 + 0.2, '']] })])).toContain(',0.3,')
  })

  it('quotes a text that holds a comma, a quote or a line break', () => {
    expect(oneText('a, "b"')).toBe('"a, ""b"""')
    expect(csvOf([source({ rows: [[T0, 1, 'one\ntwo']] })])).toContain(',"one\ntwo"\r\n')
  })

  it('never writes a text that a spreadsheet runs as a formula', () => {
    expect(oneText('=HYPERLINK("http://x")')).toBe(`"'=HYPERLINK(""http://x"")"`)
    expect(oneText('+1')).toBe("'+1")
    expect(oneText('-1')).toBe("'-1")
    expect(oneText('@SUM(A1)')).toBe("'@SUM(A1)")
    expect(oneText('\t=1')).toBe("'\t=1")
  })

  it('guards the names of the columns in the same way', () => {
    const named = source({ columns: [{ label: '=cmd', kind: 'count' }], rows: [[1]] })
    expect(csvOf([named])).toBe("'=cmd\r\n1\r\n")
  })

  it('gives each chart of a panel its own block under its name', () => {
    const [head, , , gap, second] = csvOf([source(), source({ label: 'Failure rate' })]).split('\r\n')
    expect([head, gap, second]).toEqual(['Run duration', '', 'Failure rate'])
  })
})
