import { describe, expect, it } from 'vite-plus/test'
import { canRoll, rolls, weigh } from './roll'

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

const can = (before: string, next: string): boolean => canRoll(rolls(before, next))

describe('canRoll', () => {
  it('rolls a figure of the same shape, also one that gains a digit', () => {
    expect(can('$1.78', '$2.04')).toBe(true)
    expect(can('9', '14')).toBe(true)
    expect(can('58s', '1m 02s')).toBe(true)
  })

  it('leaves a figure alone when its digits would have to come up from nothing', () => {
    expect(can('–', '14')).toBe(false)
    expect(can('0s', '1h 02m')).toBe(false)
    expect(can('0', '128')).toBe(false)
  })

  it('has nothing to do when no digit changes', () => {
    expect(can('14', '14')).toBe(false)
  })
})
