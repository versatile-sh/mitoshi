import { describe, expect, it } from 'vite-plus/test'
import { event } from './testData'
import { byDay, dayText, startOf, visitsOf } from './visits'

const read = (seq: number, time: string, over = {}) =>
  event({ seq, t: `2026-12-18T${time}:00Z`, decision: 'allow', ...over })

const rows = (entries: ReturnType<typeof read>[], zone = 'UTC') =>
  visitsOf(entries, zone).map((v) => [v.newest.seq, v.all.length])

describe('the rows of the log', () => {
  it('puts the same thing on one row while it goes on, also when others come between', () => {
    expect(
      rows([
        read(6, '10:20'),
        read(5, '10:19', { actor: 'gh|1002/bruno' }),
        read(4, '10:12'),
        read(3, '10:04'),
        read(2, '09:10'),
      ]),
    ).toEqual([
      [6, 3],
      [5, 1],
      [2, 1],
    ])
  })

  it('keeps an answer apart from the opposite one', () => {
    expect(rows([read(2, '10:01'), read(1, '10:00', { decision: 'deny' })])).toHaveLength(2)
  })

  it('gives every change a row of its own', () => {
    const change = { action: 'settings.update', target: 'settings', decision: '' }
    expect(rows([read(2, '10:01', change), read(1, '10:00', change)])).toHaveLength(2)
  })

  it('never puts two days on one row, by the clock of the reader', () => {
    const late = [read(2, '03:02'), read(1, '02:58')]
    expect(rows(late)).toHaveLength(1)
    expect(rows(late, 'America/Sao_Paulo')).toHaveLength(2)
    expect(byDay(visitsOf(late, 'America/Sao_Paulo')).map((d) => d.day)).toEqual(['2026-12-18', '2026-12-17'])
  })
})

describe('the days of a reader', () => {
  it('begin at midnight where the reader is', () => {
    expect(startOf('2026-12-18', 'UTC')).toBe('2026-12-18T00:00:00.000Z')
    expect(startOf('2026-12-18', 'America/Sao_Paulo')).toBe('2026-12-18T03:00:00.000Z')
    expect(startOf('2026-12-18', 'America/Sao_Paulo', 1)).toBe('2026-12-19T03:00:00.000Z')
  })

  it('stay whole when the clocks change in between', () => {
    expect(startOf('2026-10-25', 'Europe/Berlin')).toBe('2026-10-24T22:00:00.000Z')
    expect(startOf('2026-10-25', 'Europe/Berlin', 1)).toBe('2026-10-25T23:00:00.000Z')
  })

  it('are called by the name a person would use', () => {
    expect(dayText('2026-12-23', '2026-12-23')).toBe('Today')
    expect(dayText('2026-12-22', '2026-12-23')).toBe('Yesterday')
    expect(dayText('2026-12-18', '2026-12-23')).toBe('Friday 18 December')
    expect(dayText('2025-12-31', '2026-01-02')).toBe('Wednesday 31 December 2025')
  })
})
