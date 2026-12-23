import { describe, expect, it } from 'vite-plus/test'
import { repoTabs } from '../app/route'
import { foldVariables, readsVariables, repoVariableKeys, variablesFor } from './VariablesBar'

describe('variablesFor', () => {
  it('offers the repository chip on the repositories page', () => {
    expect(variablesFor({ name: 'repos' })).toEqual(['repo'])
  })

  it.each(['overview', 'runs'] as const)(
    'offers every variable on the page %s, whose rows are runs',
    (name) => {
      expect(variablesFor({ name })).toEqual(['repo', 'workflow', 'branch', 'event', 'actor', 'ref'])
    },
  )

  it('offers the repository on the pull requests, which are narrowed by nothing else', () => {
    expect(variablesFor({ name: 'prs' })).toEqual(['repo'])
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
