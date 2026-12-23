import { describe, expect, it } from 'vite-plus/test'
import { editPlace } from './usePlaceQuery'

describe('editPlace', () => {
  it('keeps the page and the filters it does not touch', () => {
    expect(editPlace('/insights?severity=high&new=1', (q) => q.delete('new'))).toBe('/insights?severity=high')
  })

  it('leaves no question mark behind the last filter', () => {
    expect(editPlace('/insights?new=1', (q) => q.delete('new'))).toBe('/insights')
  })

  it('writes a value so that it reads back the same', () => {
    const next = editPlace('/failures', (q) => q.set('test', 'a & b = "c"?'))
    expect(new URLSearchParams(next.split('?')[1]).get('test')).toBe('a & b = "c"?')
  })
})
