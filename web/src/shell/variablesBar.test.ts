import { describe, expect, it } from 'vite-plus/test'
import { repoTabs } from '../app/route'
import { readsVariables, repoVariableKeys, variablesFor } from './VariablesBar'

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

  it('leaves the open repository to its own header', () => {
    for (const tab of repoTabs) expect(variablesFor({ name: 'repo', repo: 'a/b', tab })).toEqual([])
  })
})

describe('repo header variables', () => {
  it('offers every variable but the repository', () => {
    expect(repoVariableKeys).toEqual(['workflow', 'branch', 'event', 'actor', 'ref'])
  })

  it('shows the chips only on the tabs that read them', () => {
    expect(repoTabs.filter(readsVariables)).toEqual(['pipelines', 'insights', 'failures', 'logs', 'trends'])
  })
})
