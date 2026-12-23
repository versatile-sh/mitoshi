import { describe, expect, it } from 'vite-plus/test'
import { cutOptions } from './pick'

const names = Array.from({ length: 1000 }, (_, i) => `service-${String(i).padStart(3, '0')}`)

describe('the options a filter draws', () => {
  it('are all of them when they fit', () => {
    expect(cutOptions(['a', 'b'], ['b'])).toEqual({ shown: ['a', 'b'], more: 0 })
  })

  it('are the first hundred of a long list, with how many are left', () => {
    const { shown, more } = cutOptions(names, [])
    expect([shown.length, shown[0], shown.at(-1), more]).toEqual([100, 'service-000', 'service-099', 900])
  })

  it('begin with the ones that are on, wherever these stand in the list', () => {
    const { shown } = cutOptions(names, ['service-731', 'service-002'])
    expect(shown.slice(0, 3)).toEqual(['service-002', 'service-731', 'service-000'])
    expect(shown).toHaveLength(100)
  })
})
