import { describe, expect, it } from 'vite-plus/test'
import { splitQuarantined } from './derive'
import type { Failure } from './types'

const fail = (id: string, quarantined?: boolean): Failure => ({
  id,
  job_id: 1,
  kind: 'test',
  title: id,
  message: '',
  excerpt: null,
  hint: '',
  ...(quarantined ? { quarantined } : {}),
})

describe('splitQuarantined', () => {
  describe('with quarantined and ordinary failures', () => {
    it('keeps the ordinary ones as active and lists the others apart', () => {
      const r = splitQuarantined([fail('a'), fail('b', true), fail('c')])
      expect(r.active.map((f) => f.id)).toEqual(['a', 'c'])
      expect(r.quarantined.map((f) => f.id)).toEqual(['b'])
    })
  })

  describe('without failures', () => {
    it('returns two empty lists', () => {
      expect(splitQuarantined([])).toEqual({ active: [], quarantined: [] })
    })
  })
})
