import { describe, expect, it } from 'vite-plus/test'
import { repoTabs } from '../app/route'
import { foldVariables, readsVariables, repoVariableKeys, variablesFor } from './VariablesBar'

describe('variablesFor', () => {
  it('offers the repository chip on the repositories page', () => {
    expect(variablesFor({ name: 'repos' })).toEqual(['repo'])
  })

  it('offers every variable on the fleet overview', () => {
    expect(variablesFor({ name: 'overview' })).toEqual([
      'repo',
      'workflow',
      'branch',
      'event',
      'actor',
      'ref',
    ])
  })

  it('offers what the rows of a fleet page carry', () => {
    expect(variablesFor({ name: 'pick', tab: 'insights' })).toEqual(['repo', 'workflow'])
    expect(variablesFor({ name: 'pick', tab: 'logs' })).toEqual(['repo', 'workflow'])
    expect(variablesFor({ name: 'failures' })).toEqual(['repo', 'workflow'])
  })

  it('leaves the open repository to its own header', () => {
    for (const tab of repoTabs) expect(variablesFor({ name: 'repo', repo: 'a/b', tab })).toEqual([])
  })
})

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

describe('repo header variables', () => {
  it('offers every variable but the repository', () => {
    expect(repoVariableKeys).toEqual(['workflow', 'branch', 'event', 'actor', 'ref'])
  })

  it('shows the chips only on the tabs that read them', () => {
    expect(repoTabs.filter(readsVariables)).toEqual(['runs', 'insights', 'failures', 'logs', 'trends'])
  })
})
