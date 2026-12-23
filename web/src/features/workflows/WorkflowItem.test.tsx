import { afterAll, describe, expect, it, vi } from 'vite-plus/test'
import { drawn } from '../../testing/samples'
import { runAt } from '../repos/runAt.fixture'
import { workflowRows } from './derive'
import { WorkflowItem } from './WorkflowItem'

const PLACE = '/r/o/a/workflows'
const AT = '2026-12-20T10:00:00Z'

vi.stubGlobal('location', { pathname: PLACE, search: '' })
afterAll(() => vi.unstubAllGlobals())

const item = (selected: boolean): string => {
  const runs = [{ ...runAt(AT), workflow: 'ci' }]
  const [row] = workflowRows([], runs, runs)
  return row
    ? drawn(<WorkflowItem repo="o/a" row={row} selected={selected} now={Date.parse(AT)} />, PLACE)
    : ''
}

describe('WorkflowItem', () => {
  it('marks the workflow that is open, by which the list brings it into sight', () => {
    expect(item(true)).toMatch(/^<li class="is-open">/)
    expect(item(true)).toContain('aria-current')
  })

  it('marks no other', () => {
    expect(item(false)).toMatch(/^<li>/)
    expect(item(false)).not.toContain('aria-current')
  })
})
