import { describe, expect, it } from 'vite-plus/test'
import { csvOf, type CsvColumn } from './csv'

type Row = { name: string; value: number | null }

const columns: CsvColumn<Row>[] = [
  ['name', (r) => r.name],
  ['value', (r) => r.value],
]

describe('csvOf', () => {
  it('has a head and a line per row', () => {
    expect(csvOf(columns, [{ name: 'ci', value: 1.5 }])).toBe('name,value\r\nci,1.5\r\n')
  })

  it('leaves out what is not known', () => {
    expect(
      csvOf(columns, [
        { name: '', value: null },
        { name: 'a', value: Number.NaN },
      ]),
    ).toBe('name,value\r\n,\r\na,\r\n')
  })

  it('quotes commas, quotes and lines', () => {
    expect(csvOf(columns, [{ name: 'a "b", c\nd', value: 0 }])).toBe('name,value\r\n"a ""b"", c\nd",0\r\n')
  })

  it('never writes a text that a spreadsheet would run', () => {
    for (const text of ['=1+1', '+1', '-1', '@SUM(A1)', '\tx'])
      expect(csvOf(columns, [{ name: text, value: -2 }])).toBe(`name,value\r\n'${text},-2\r\n`)
  })
})
