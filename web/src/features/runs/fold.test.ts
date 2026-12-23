import { describe, expect, it } from 'vite-plus/test'
import { underWorkflow } from '../../lib/workflow'
import type { RunSummary } from '../../model/types'
import { runOf } from '../shares/fixture'
import { linesOf, systemsOf } from './fold'

let id = 0

const update = (name: string, repo = 'o/a'): RunSummary =>
  underWorkflow(
    runOf({ id: ++id, repo, workflow: `${name} - Update #${id}`, title: `${name} - Update #${id}` }),
  )

const ci = (repo = 'o/a'): RunSummary => runOf({ id: ++id, repo, workflow: 'ci' })

describe('linesOf', () => {
  it('puts the updates of Dependabot in one repository on one line, where the newest of them stands', () => {
    const runs = [ci(), update('pip in /.'), ci(), update('npm_and_yarn in /web'), update('pip in /b')]
    const lines = linesOf(runs)
    expect(lines.map((l) => l.kind)).toEqual(['run', 'updates', 'run'])
    expect(lines[1]).toMatchObject({ repo: 'o/a', runs: [runs[1], runs[3], runs[4]] })
  })

  it('keeps the repositories apart', () => {
    const lines = linesOf([update('pip in /.'), update('pip in /.', 'o/b'), update('pip in /b')])
    expect(lines.map((l) => [l.kind, l.key])).toEqual([
      ['updates', 'updates/o/a'],
      ['run', expect.stringContaining('o/b/')],
    ])
  })

  it('leaves a list without updates as it is', () => {
    const runs = [ci(), ci('o/b')]
    expect(linesOf(runs).map((l) => l.kind === 'run' && l.run)).toEqual(runs)
  })
})

describe('systemsOf', () => {
  it('names each package system once, the one with most updates first', () => {
    const runs = [update('go_modules in /.'), update('npm_and_yarn in /a'), update('npm_and_yarn in /b')]
    expect(systemsOf(runs)).toBe('npm 2, Go modules')
  })
})
