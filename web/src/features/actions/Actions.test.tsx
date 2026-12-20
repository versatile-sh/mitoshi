import { isValidElement, type ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import type { Run } from '../../model/types'
import { ActionNote, ConfirmView } from './ActionDialog'
import { PrButtons } from './PrActions'
import { RunButtons, RunMenuItems } from './RunActions'
import type { Gate } from './derive'

const run: Run = {
  provider: 'github',
  repo: 'o/r',
  id: 42,
  attempt: 1,
  workflow: 'ci',
  workflow_path: '.github/workflows/ci.yml',
  status: 'completed',
  conclusion: 'failure',
  created_at: '2026-12-20T10:00:00Z',
}

const open: Gate = { mode: 'open' }
const locked: Gate = { mode: 'locked', reason: 'Needs the maintainer role' }
const noop = (): void => undefined

const runHtml = (r: Run, gate: Gate): string =>
  renderToStaticMarkup(<RunButtons run={r} gate={gate} onOpen={noop} />)

const menuHtml = (r: Run, gate: Gate): string =>
  renderToStaticMarkup(<RunMenuItems run={r} gate={gate} onOpen={noop} close={noop} />)

type SelectProps = { onSelect?: () => void; children?: ReactNode }

const selects = (node: ReactNode): (() => void)[] => {
  if (!isValidElement<SelectProps>(node)) return []
  const own = typeof node.props.onSelect === 'function' ? [node.props.onSelect] : []
  return [...own, ...[node.props.children].flat().flatMap(selects)]
}

const going: Run = { ...run, status: 'in_progress' }

const checks = {
  total: 3,
  success: 3,
  failure: 0,
  running: 0,
  queued: 0,
  skipped: 0,
  cancelled: 0,
  state: 'success' as const,
  required_failing: [],
}

const prHtml = (
  pr: Parameters<typeof PrButtons>[0]['pr'],
  gate: Gate,
  methods: ('merge' | 'squash')[] = ['merge', 'squash'],
  flags: { canApprove?: boolean; canMerge?: boolean } = {},
): string => renderToStaticMarkup(<PrButtons pr={pr} gate={gate} methods={methods} onApprove={noop} onMerge={noop} {...flags} />)

describe('RunButtons', () => {
  it('renders nothing when the feature is off', () => {
    expect(runHtml(run, { mode: 'hidden' })).toBe('')
  })

  it('offers Rerun and the More menu on a finished run', () => {
    const out = runHtml(run, open)
    expect(out).toContain('Rerun')
    expect(out).toContain('aria-label="More run actions"')
    expect(out).not.toContain('Run workflow')
    expect(out).not.toContain('Cancel run')
  })

  it('offers only the More menu, not Rerun, while the run is going', () => {
    const { conclusion: _done, ...rest } = going
    const out = runHtml(rest, open)
    expect(out).toContain('aria-label="More run actions"')
    expect(out).not.toContain('>Rerun<')
    expect(out).not.toContain('Cancel run')
  })

  it('skips the More menu on a finished run that names no workflow file', () => {
    const { workflow_path: _omit, ...rest } = run
    expect(runHtml(rest, open)).not.toContain('More run actions')
  })

  it('disables Rerun and says why when the role cannot act', () => {
    const out = runHtml(run, locked)
    expect(out).toMatch(/<button[^>]*disabled=""[^>]*>[^]*Rerun/)
    expect(out).toContain('Needs the maintainer role')
  })
})

describe('RunMenuItems', () => {
  it('lists Run workflow on a finished run, without Cancel run', () => {
    const out = menuHtml(run, open)
    expect(out).toContain('Run workflow')
    expect(out).not.toContain('Cancel run')
  })

  it('lists Cancel run before Run workflow while the run is going', () => {
    const out = menuHtml(going, open)
    expect(out.indexOf('Cancel run')).toBeGreaterThan(-1)
    expect(out.indexOf('Cancel run')).toBeLessThan(out.indexOf('Run workflow'))
  })

  it('skips Run workflow when the run names no workflow file', () => {
    const { workflow_path: _omit, ...rest } = going
    const out = menuHtml(rest, open)
    expect(out).toContain('Cancel run')
    expect(out).not.toContain('Run workflow')
  })

  it('disables its items when the role cannot act', () => {
    const out = menuHtml(going, locked)
    expect(out.match(/disabled=""/g)).toHaveLength(2)
  })

  it('enables its items for a role that can act', () => {
    expect(menuHtml(going, open)).not.toContain('disabled=""')
  })

  it('closes the menu before it opens the dialog of the chosen action', () => {
    const calls: string[] = []
    const items = RunMenuItems({ run: going, gate: open, onOpen: (d) => calls.push(d), close: () => calls.push('close') })
    const [cancel, dispatch] = selects(items)
    cancel?.()
    dispatch?.()
    expect(calls).toEqual(['close', 'cancel', 'close', 'dispatch'])
  })
})

describe('PrButtons', () => {
  const ready = { state: 'open' as const, draft: false, checks }

  it('renders nothing when the feature is off', () => {
    expect(prHtml(ready, { mode: 'hidden' })).toBe('')
  })

  it('enables Approve and Merge on an open pull request with green checks', () => {
    const out = prHtml(ready, open)
    expect(out).toContain('Approve')
    expect(out).toContain('Merge')
    expect(out).not.toContain('disabled=""')
  })

  it('disables Merge for a draft and for failing checks, keeping Approve', () => {
    const draft = prHtml({ ...ready, draft: true }, open)
    expect(draft).toMatch(/<button[^>]*disabled=""[^>]*>[^]*Merge/)
    const failing = prHtml({ ...ready, checks: { ...checks, state: 'failure', failure: 1 } }, open)
    expect(failing).toMatch(/<button[^>]*disabled=""[^>]*>[^]*Merge/)
    expect(failing).not.toMatch(/<button[^>]*disabled=""[^>]*>[^]*Approve/)
  })

  it('hides Approve while the server has approving off', () => {
    expect(prHtml(ready, open, undefined, { canApprove: false })).not.toContain('Approve')
  })

  it('disables Merge without the maintain permission', () => {
    expect(prHtml(ready, open, undefined, { canMerge: false })).toMatch(/<button[^>]*disabled=""[^>]*>[^]*Merge/)
  })

  it('disables both with the role reason when the role cannot act', () => {
    const out = prHtml(ready, locked)
    expect(out.match(/disabled=""/g)).toHaveLength(2)
  })

  it('disables Merge when the repository allows no method', () => {
    expect(prHtml(ready, open, [])).toMatch(/<button[^>]*disabled=""[^>]*>[^]*Merge/)
  })
})

const view = (over: Partial<Parameters<typeof ConfirmView>[0]> = {}): string =>
  renderToStaticMarkup(
    <ConfirmView confirm="Merge" busy={false} error={null} onConfirm={noop} onCancel={noop} {...over}>
      <p>Merge it?</p>
    </ConfirmView>,
  )

describe('ConfirmView', () => {
  it('asks with a Cancel and a confirm button', () => {
    const out = view()
    expect(out).toContain('Merge it?')
    expect(out).toContain('Cancel')
    expect(out).toMatch(/<button[^>]*type="submit"[^>]*>[^]*Merge/)
    expect(out).not.toContain('role="alert"')
  })

  it('disables confirm while sending and says so', () => {
    const out = view({ busy: true })
    expect(out).toMatch(/<button[^>]*disabled=""[^>]*type="submit"|<button[^>]*type="submit"[^>]*disabled=""/)
    expect(out).toContain('Sending')
  })

  it('shows the error inline so the person can retry', () => {
    expect(view({ error: 'Merge blocked' })).toMatch(/role="alert"[^>]*>Merge blocked/)
  })

  it('disables confirm when the form is invalid', () => {
    expect(view({ disabled: true })).toMatch(/disabled=""/)
  })

  it('calls nothing on render', () => {
    const onConfirm = vi.fn()
    view({ onConfirm })
    expect(onConfirm).not.toHaveBeenCalled()
  })
})

describe('ActionNote', () => {
  it('shows nothing without a status', () => {
    expect(renderToStaticMarkup(<ActionNote status={null} onDismiss={noop} />)).toBe('')
  })

  it('shows success and the demo note as information and an error as danger', () => {
    const done = renderToStaticMarkup(<ActionNote status={{ kind: 'done', message: 'Merged #7.' }} onDismiss={noop} />)
    expect(done).toContain('tone-info')
    expect(done).toContain('Merged #7.')
    const demo = renderToStaticMarkup(<ActionNote status={{ kind: 'demo', message: 'Demo: not sent.' }} onDismiss={noop} />)
    expect(demo).toContain('Demo: not sent.')
    const bad = renderToStaticMarkup(<ActionNote status={{ kind: 'error', message: 'Merge blocked' }} onDismiss={noop} />)
    expect(bad).toContain('tone-danger')
  })
})
