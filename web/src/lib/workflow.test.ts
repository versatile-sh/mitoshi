import { describe, expect, it } from 'vite-plus/test'
import { askedWorkflow, underWorkflow, workflowOf } from './workflow'
import cases from './workflow.cases.json'

describe('workflowOf', () => {
  it('puts every update of Dependabot under its package system, and leaves the name a person wrote', () => {
    expect(Object.keys(cases).length).toBeGreaterThan(10)
    for (const [name, workflow] of Object.entries(cases))
      expect([name, workflowOf(name)]).toEqual([name, workflow])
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
