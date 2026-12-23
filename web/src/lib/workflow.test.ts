import { describe, expect, it } from 'vite-plus/test'
import { askedWorkflow, underWorkflow, workflowOf } from './workflow'

describe('workflowOf', () => {
  it('puts every update of Dependabot under its package system', () => {
    expect(workflowOf('npm_and_yarn in /examples/shared for glob - Update #1810799602')).toBe(
      'Dependabot · npm',
    )
    expect(workflowOf('npm_and_yarn in /docs, /examples/jest - Update #1810799403')).toBe('Dependabot · npm')
    expect(workflowOf('go_modules in /. - Update #1810799401')).toBe('Dependabot · Go modules')
    expect(workflowOf('github_actions in /., /action/cache - Update #1810799409')).toBe(
      'Dependabot · GitHub Actions',
    )
    expect(workflowOf('docker_compose in /. - Update #7')).toBe('Dependabot · docker compose')
  })

  it('leaves the name a person wrote', () => {
    for (const name of ['ci', 'Deploy in production', 'Update #12', 'build in docker - Update', ''])
      expect(workflowOf(name)).toBe(name)
  })
})

describe('askedWorkflow', () => {
  it('asks for one workflow, and never for a group the server does not know', () => {
    expect(askedWorkflow(['ci'])).toBe('ci')
    expect(askedWorkflow([])).toBeUndefined()
    expect(askedWorkflow(['ci', 'docs'])).toBeUndefined()
    expect(askedWorkflow([workflowOf('pip in /. - Update #3')])).toBeUndefined()
  })
})

describe('underWorkflow', () => {
  it('changes only what is under another name', () => {
    const ci = { workflow: 'ci', id: 1 }
    expect(underWorkflow(ci)).toBe(ci)
    expect(underWorkflow({ workflow: 'pip in /. - Update #3', id: 2 })).toEqual({
      workflow: 'Dependabot · pip',
      id: 2,
    })
  })
})
