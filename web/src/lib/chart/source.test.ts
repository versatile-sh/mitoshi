import { describe, expect, it } from 'vite-plus/test'
import { teller } from './source'

const DAY = 86_400_000
const T0 = Date.parse('2026-01-05T00:00:00Z')

describe('teller', () => {
  it('writes a number in full, in the unit of its column', () => {
    expect(teller({ label: 'Median', kind: 'seconds' }, [95], 'UTC')(95)).toBe('1m 35s')
    expect(teller({ label: 'Rate', kind: 'percent' }, [27.27], 'UTC')(27.27)).toBe('27.3%')
  })

  it('lets a column write its numbers its own way', () => {
    const column = { label: 'Memory', kind: 'count' as const, say: (v: number) => `${v} MB` }
    expect(teller(column, [512], 'UTC')(512)).toBe('512 MB')
  })

  it('writes days alone when every time starts one, and the hour as soon as one does not', () => {
    const column = { label: 'From', kind: 'time' as const }
    const days = teller(column, [T0, T0 + DAY], 'UTC')(T0)
    const hours = teller(column, [T0, T0 + DAY / 2], 'UTC')(T0)
    expect(days).not.toContain(':')
    expect(hours).toContain('00:00')
  })

  it('writes a dash for what was not measured', () => {
    const tell = teller({ label: 'Median', kind: 'seconds' }, [null], 'UTC')
    expect([tell(null), tell(undefined), tell(''), tell(Number.NaN)]).toEqual(['–', '–', '–', '–'])
    expect(teller({ label: 'From', kind: 'time' }, [], 'UTC')(Number.MAX_VALUE)).toBe('–')
  })

  it('writes a text as it is', () => {
    expect(teller({ label: 'Name', kind: 'text' }, ['<b>'], 'UTC')('<b>')).toBe('<b>')
  })
})
