import { describe, expect, it } from 'vite-plus/test'
import { runIdLabel, runMeta, runName, runWorkflowLine } from './runName'

describe('runName', () => {
  it('prefers the display title', () => {
    expect(runName({ title: 'Fix cache key', workflow: 'ci', number: 7 })).toBe('Fix cache key')
  })

  it('falls back to the workflow and its run number', () => {
    expect(runName({ workflow: 'ci', number: 1117 })).toBe('ci #1117')
    expect(runName({ title: '  ', workflow: 'ci', number: 1117 })).toBe('ci #1117')
  })

  it('names a run stored without a number by its workflow', () => {
    expect(runName({ workflow: 'ci' })).toBe('ci')
  })

  it('does not repeat the workflow when the title is the workflow', () => {
    expect(runName({ title: 'ci', workflow: 'ci', number: 9 })).toBe('ci #9')
    expect(runName({ title: 'ci', workflow: 'ci' })).toBe('ci')
  })
})

describe('an update of Dependabot', () => {
  const title = 'go_modules in /. - Update #1810799401'

  it('is named in words, with Dependabot and the run number beside it', () => {
    for (const workflow of [title, 'Dependabot']) {
      expect(runName({ title, workflow, number: 53 })).toBe('Go modules in /')
      expect(runWorkflowLine({ title, workflow, number: 53 })).toBe('Dependabot #53')
    }
  })
})

describe('runWorkflowLine', () => {
  it('shows the workflow and number under a real title', () => {
    expect(runWorkflowLine({ title: 'Fix cache key', workflow: 'ci', number: 7 })).toBe('ci #7')
    expect(runWorkflowLine({ title: 'Fix cache key', workflow: 'ci' })).toBe('ci')
  })

  it('is empty when the name is already the workflow', () => {
    expect(runWorkflowLine({ workflow: 'ci', number: 7 })).toBeNull()
    expect(runWorkflowLine({ title: 'ci', workflow: 'ci' })).toBeNull()
  })
})

describe('runMeta', () => {
  it('lists branch, short commit and actor', () => {
    expect(runMeta({ branch: 'main', sha: '0123456789abcdef', actor: 'dev' })).toEqual([
      'main',
      '0123456',
      'dev',
    ])
  })

  it('skips what is missing', () => {
    expect(runMeta({ actor: 'dev' })).toEqual(['dev'])
    expect(runMeta({})).toEqual([])
  })
})

describe('runIdLabel', () => {
  it('labels the id and never uses a hash sign', () => {
    expect(runIdLabel(50322554217)).toBe('id 50322554217')
  })
})
