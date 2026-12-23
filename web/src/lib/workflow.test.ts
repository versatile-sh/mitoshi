import { describe, expect, it } from 'vite-plus/test'
import { askedWorkflow, DEPENDABOT, streamOf, underWorkflow, updateOf, workflowOf } from './workflow'
import cases from './workflow.cases.json'

const glob = 'npm_and_yarn in /examples/shared for glob - Update #1810799602'

const streamOfUpdate = (title: string): string => streamOf(underWorkflow({ workflow: title, title }))

describe('workflowOf', () => {
  it('puts every update of Dependabot under its name', () => {
    expect(workflowOf(glob)).toBe(DEPENDABOT)
    expect(workflowOf('github_actions in /., /action/cache - Update #1810799409')).toBe(DEPENDABOT)
  })

  it('leaves the name a person wrote', () => {
    for (const name of ['ci', 'Deploy in production', 'Update #12', 'build in docker - Update', ''])
      expect(workflowOf(name)).toBe(name)
  })
})

describe('updateOf', () => {
  it('tells the package system, the folder and the package', () => {
    expect(updateOf(glob)).toEqual({ system: 'npm', text: 'npm in /examples/shared for glob' })
    expect(updateOf('go_modules in /. - Update #1')).toEqual({
      system: 'Go modules',
      text: 'Go modules in /',
    })
    expect(updateOf('docker_compose in /. - Update #7')?.system).toBe('docker compose')
  })

  it('names the first of many folders and counts the others', () => {
    expect(updateOf('github_actions in /., /action/cache - Update #2')?.text).toBe(
      'GitHub Actions in / and 1 more folder',
    )
    expect(updateOf('npm_and_yarn in /docs, /a, /b - Update #3')?.text).toBe(
      'npm in /docs and 2 more folders',
    )
  })

  it('is nothing for the name of a workflow', () => {
    expect(updateOf('ci')).toBeNull()
    expect(updateOf(undefined)).toBeNull()
  })

  it('says of every name what the server says on the card of a link', () => {
    expect(Object.keys(cases).length).toBeGreaterThan(10)
    for (const [name, update] of Object.entries(cases))
      expect([name, updateOf(name)?.text ?? null, workflowOf(name)]).toEqual([
        name,
        update,
        update === null ? name : DEPENDABOT,
      ])
  })
})

describe('streamOf', () => {
  it('is the workflow of a run', () => {
    expect(streamOf({ workflow: 'ci', title: 'Fix the cache' })).toBe('ci')
  })

  it('follows an update from one number to the next and apart from the others', () => {
    const next = 'npm_and_yarn in /examples/shared for glob - Update #1810800000'
    const other = 'npm_and_yarn in /examples/shared for vite - Update #1810800001'
    expect(streamOfUpdate(next)).toBe(streamOfUpdate(glob))
    expect(streamOfUpdate(other)).not.toBe(streamOfUpdate(glob))
  })
})

describe('askedWorkflow', () => {
  it('asks for one workflow, and never for a group the server does not know', () => {
    expect(askedWorkflow(['ci'])).toBe('ci')
    expect(askedWorkflow([])).toBeUndefined()
    expect(askedWorkflow(['ci', 'docs'])).toBeUndefined()
    expect(askedWorkflow([DEPENDABOT])).toBeUndefined()
  })
})

describe('underWorkflow', () => {
  it('changes only what is under another name', () => {
    const ci = { workflow: 'ci', id: 1 }
    expect(underWorkflow(ci)).toBe(ci)
    expect(underWorkflow({ workflow: glob, id: 2 })).toEqual({ workflow: DEPENDABOT, id: 2 })
  })
})
