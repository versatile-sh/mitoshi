import { describe, expect, it } from 'vite-plus/test'
import { editHash } from './useHashQuery'

describe('editHash', () => {
  it('keeps the page and the filters it does not touch', () => {
    expect(editHash('#/insights?severity=high&new=1', (q) => q.delete('new'))).toBe(
      '#/insights?severity=high',
    )
  })

  it('leaves no question mark behind the last filter', () => {
    expect(editHash('#/insights?new=1', (q) => q.delete('new'))).toBe('#/insights')
  })

  it('writes a value so that it reads back the same', () => {
    const next = editHash('#/failures', (q) => q.set('test', 'a & b = "c"?'))
    expect(new URLSearchParams(next.split('?')[1]).get('test')).toBe('a & b = "c"?')
  })
})
