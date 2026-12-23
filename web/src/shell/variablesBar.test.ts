import { describe, expect, it } from 'vite-plus/test'
import { foldVariables } from './VariablesBar'

describe('foldVariables', () => {
  it('keeps one filter in reach on a phone and folds the rest', () => {
    expect(foldVariables(['repo', 'workflow', 'branch'], true)).toEqual({
      shown: ['repo'],
      folded: ['workflow', 'branch'],
    })
  })

  it('keeps the first filter in reach on a wide screen too, and folds the rest from three on', () => {
    expect(foldVariables(['workflow', 'branch', 'event'], false)).toEqual({
      shown: ['workflow'],
      folded: ['branch', 'event'],
    })
  })

  it('folds nothing when one or two filters fit at a glance', () => {
    expect(foldVariables(['repo'], true).folded).toEqual([])
    expect(foldVariables(['repo', 'workflow'], false)).toEqual({ shown: ['repo', 'workflow'], folded: [] })
  })
})
