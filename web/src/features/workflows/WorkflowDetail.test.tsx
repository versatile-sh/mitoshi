import { afterAll, describe, expect, it, vi } from 'vite-plus/test'
import type { WorkflowView } from '../../app/route'
import { DEPENDABOT } from '../../lib/workflow'
import { drawn } from '../../testing/samples'
import { runAt } from '../repos/runAt.fixture'
import { workflowRows } from './derive'
import { WorkflowDetail } from './WorkflowDetail'

const PLACE = '/r/o/a/workflows'
const AT = '2026-12-20T10:00:00Z'

vi.stubGlobal('location', { pathname: PLACE, search: '' })
afterAll(() => vi.unstubAllGlobals())

const detail = (name: string, path: string, view: WorkflowView): string => {
  const runs = [{ ...runAt(AT), workflow: name }]
  const [row] = workflowRows([{ id: 1, name, path, state: 'active', disabled: false }], runs, runs)
  if (!row) return ''
  return drawn(<WorkflowDetail repo="o/a" row={row} view={view} now={Date.parse(AT)} alone={false} />, PLACE)
}

describe('WorkflowDetail', () => {
  it('shows the runs of what GitHub starts without a file, also when the address asks for the file', () => {
    const html = detail(DEPENDABOT, 'dynamic/dependabot/dependabot-updates', 'file')
    expect(html).toContain('GitHub runs it without a file in the repository.')
    expect(html).toContain('Runs of Dependabot')
    expect(html).not.toContain('>File<')
    expect(html).not.toContain('dynamic/')
  })

  it('offers the file of a workflow of the repository', () => {
    const html = detail('ci', '.github/workflows/ci.yml', 'runs')
    expect(html).toContain('>File<')
    expect(html).toContain('.github/workflows/ci.yml')
  })
})
