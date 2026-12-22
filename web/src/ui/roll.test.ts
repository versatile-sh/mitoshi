import { describe, expect, it } from 'vite-plus/test'
import { rolls, weigh } from './roll'

describe('weigh', () => {
  it('reads a duration by its units', () => {
    expect(weigh('1h 02m')).toBeGreaterThan(weigh('58m 10s'))
    expect(weigh('27.3%')).toBeGreaterThan(weigh('9.9%'))
    expect(weigh('$1,204')).toBe(1204)
    expect(weigh('–')).toBe(0)
  })
})

describe('rolls', () => {
  it('rolls only the digits that changed', () => {
    expect(rolls('32m 06s', '32m 16s')).toEqual([null, null, null, null, '0', null, null])
  })

  it('matches digits by their place, so a longer number gets its new digit in front', () => {
    expect(rolls('9', '14')).toEqual([' ', '9'])
  })

  it('matches the units that both figures have', () => {
    expect(rolls('58s', '1m 02s')).toEqual([' ', null, null, '5', '8', null])
  })

  it('has nothing to roll for the same figure or for words', () => {
    expect(rolls('14', '14')).toEqual([null, null])
    expect(rolls('14', '–')).toEqual([null])
  })
})
