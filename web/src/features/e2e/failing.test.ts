import { describe, expect, it } from 'vite-plus/test'
import { failingText } from './failing'

const said = (total: number, still: number, quarantined = 0) =>
  failingText({ total, failing: { still, quarantined } })

describe('the line under the number of the failing tests', () => {
  it('says how many of them failed in their newest run too', () => {
    expect(said(20, 1)).toBe('1 still failing')
    expect(said(1_500, 1_200)).toBe('1,200 still failing')
    expect(said(3, 0)).toBe('all passed since')
  })

  it('counts the quarantined ones apart, which still are in the list', () => {
    expect(said(20, 1, 2)).toBe('1 still failing, 2 quarantined')
    expect(said(20, 0, 2)).toBe('2 quarantined, the others passed since')
    expect(said(2, 0, 2)).toBe('all quarantined')
  })

  it('has words for none, and says nothing that the answer does not', () => {
    expect(said(0, 0)).toBe('none in this time range')
    expect(failingText({ total: 3, failing: null })).toBeUndefined()
  })
})
