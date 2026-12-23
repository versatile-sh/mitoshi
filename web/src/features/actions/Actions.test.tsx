import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import type { Run } from '../../model/types'
import type { ButtonProps } from '../../ui/Button'
import type { PickerProps } from '../../ui/Picker'
import { job, view } from '../run/testViews'
import type { ActionDialogProps } from './ActionDialog'
import type { Gate } from './derive'
import { RunActions, RunButtons, RunMenuItems, type RunDialog } from './RunActions'
import { PrButtons, PrMenuItems } from './PrActions'
import { RunConfirm } from './RunConfirm'
import type { RunAsk } from './runQuestion'
import type { ActionStatus } from './types'

const held = vi.hoisted(() => {
  const buttons: ButtonProps[] = []
  const pickers: PickerProps[] = []
  const questions: ActionDialogProps[] = []
  const now: { runGate: Gate; status: ActionStatus | null } = { runGate: { mode: 'open' }, status: null }
  const run = vi.fn((_path: string, _body: unknown, _done: string) => Promise.resolve(true))
  return { buttons, pickers, questions, now, run, clear: vi.fn() }
})

vi.mock('../../ui', async (original) => {
  const ui = await original<typeof import('../../ui')>()
  return {
    ...ui,
    Button: (props: ButtonProps) => {
      held.buttons.push(props)
      return <ui.Button {...props} />
    },
    Picker: (props: PickerProps) => {
      held.pickers.push(props)
      return <ui.Picker {...props} />
    },
    Dialog: ({ title, children }: { title: ReactNode; children: ReactNode }) => (
      <section>
        <h2>{title}</h2>
        {children}
      </section>
    ),
  }
})

vi.mock('./ActionDialog', async (original) => {
  const real = await original<typeof import('./ActionDialog')>()
  return {
    ...real,
    ActionDialog: (props: ActionDialogProps) => {
      held.questions.push(props)
      return <real.ActionDialog {...props} />
    },
  }
})

vi.mock('./useGitHubActions', () => ({
  useGitHubActions: () => ({
    caps: undefined,
    gate: { mode: 'open' },
    runGate: held.now.runGate,
    busy: false,
    status: held.now.status,
    clear: held.clear,
    run: held.run,
  }),
}))

const run: Run = {
  provider: 'github',
  repo: 'o/r',
  id: 42,
  attempt: 1,
  workflow: 'ci',
  workflow_path: '.github/workflows/ci.yml',
  branch: 'fix/cache',
  status: 'completed',
  conclusion: 'failure',
  created_at: '2026-12-20T10:00:00Z',
}
const passed: Run = { ...run, conclusion: 'success' }
const going: Run = { ...run, status: 'in_progress', conclusion: '' }

const open: Gate = { mode: 'open' }
const locked: Gate = { mode: 'locked', reason: 'Needs the maintainer role' }
const noop = (): void => undefined

const buttonsHtml = (
  r: Run,
  gate: Gate,
  onOpen: (d: RunDialog) => void = noop,
  more?: () => ReactNode,
): string => renderToStaticMarkup(<RunButtons run={r} gate={gate} onOpen={onOpen} more={more} />)

const menuHtml = (r: Run, gate: Gate): string =>
  renderToStaticMarkup(<RunMenuItems run={r} gate={gate} onOpen={noop} close={noop} />)

const pageHtml = (r: Run): string => renderToStaticMarkup(<RunActions run={r} />)

const ASKS: RunAsk[] = ['rerun', 'rerun-failed', 'cancel']

const askHtml = (ask: RunAsk, onClose: () => void = noop): string =>
  renderToStaticMarkup(
    <RunConfirm
      ask={ask}
      run={run}
      gh={{ busy: false, status: held.now.status, run: held.run }}
      onClose={onClose}
    />,
  )

const press = (text: string): void => {
  const button = held.buttons.find((b) => b.children === text && b.onClick)
  if (!button) throw new Error(`no button says ${text}`)
  Reflect.apply(button.onClick ?? noop, null, [])
}

const choicesOf = (label: string): PickerProps => {
  const found = held.pickers.find((p) => p.label === label)
  if (!found) throw new Error(`no choices are called ${label}`)
  return found
}

const questionOf = (confirm: string): ActionDialogProps => {
  const found = held.questions.find((q) => q.confirm === confirm)
  if (!found) throw new Error(`no question is confirmed with ${confirm}`)
  return found
}

beforeEach(() => {
  held.buttons.length = 0
  held.pickers.length = 0
  held.questions.length = 0
  held.now.runGate = open
  held.now.status = null
  held.run.mockClear()
  held.clear.mockClear()
})

describe('RunButtons', () => {
  describe('on a run that failed', () => {
    it('offers Run again with all jobs or only the failed ones, and no way to cancel', () => {
      const html = buttonsHtml(run, open)
      expect(html).toContain('Run again')
      expect(html).not.toContain('Cancel run')
      expect(choicesOf('Run again').options.map((o) => o.text)).toEqual(['All jobs', 'Only the failed jobs'])
    })

    it('asks about the choice that was made', () => {
      const asked = vi.fn()
      buttonsHtml(run, open, asked)
      choicesOf('Run again').onSelect('rerun')
      choicesOf('Run again').onSelect('rerun-failed')
      choicesOf('Run again').onSelect('delete')
      expect(asked.mock.calls).toEqual([['rerun'], ['rerun-failed']])
    })
  })

  describe('on a run that passed', () => {
    it('offers Run again as one button, because no job failed', () => {
      const asked = vi.fn()
      buttonsHtml(passed, open, asked)
      expect(held.pickers).toHaveLength(0)
      press('Run again')
      expect(asked.mock.calls).toEqual([['rerun']])
    })
  })

  describe('while the run is going', () => {
    it('offers Cancel run and not Run again', () => {
      const asked = vi.fn()
      const html = buttonsHtml(going, open, asked)
      expect(html).not.toContain('Run again')
      press('Cancel run')
      expect(asked.mock.calls).toEqual([['cancel']])
    })
  })

  describe('when the role or the server does not allow it', () => {
    it('keeps the button in sight, greyed out, and says why', () => {
      const html = buttonsHtml(run, locked)
      expect(html).toMatch(/<button[^>]*disabled=""[^>]*>[^]*?Run again/)
      expect(html).toContain('Needs the maintainer role')
      expect(buttonsHtml(going, locked)).toMatch(/<button[^>]*disabled=""[^>]*>[^]*?Cancel run/)
    })
  })

  it('offers no action while it is not known what is allowed', () => {
    const html = buttonsHtml(run, { mode: 'hidden' })
    expect(html).not.toContain('Run again')
    expect(html).toContain('More run actions')
  })

  it('has a menu for the rest only when there is a rest', () => {
    const { workflow_path: _path, ...bare } = run
    expect(buttonsHtml(run, open)).toContain('More run actions')
    expect(buttonsHtml(bare, open)).not.toContain('More run actions')
    expect(buttonsHtml({ ...bare, url: 'https://github.com/o/r/actions/runs/42' }, open)).toContain(
      'More run actions',
    )
    expect(buttonsHtml(bare, open, noop, () => <a>Service logs</a>)).toContain('More run actions')
  })
})

describe('RunMenuItems', () => {
  it('starts the workflow on a branch and opens the run on GitHub', () => {
    const html = menuHtml({ ...run, url: 'https://github.com/o/r/actions/runs/42' }, open)
    expect(html).toContain('Run workflow')
    expect(html).toContain('href="https://github.com/o/r/actions/runs/42"')
    expect(html).not.toContain('disabled=""')
  })

  it('marks once that GitHub opens outside', () => {
    const { workflow_path: _path, ...bare } = run
    const html = menuHtml({ ...bare, url: 'https://github.com/o/r/actions/runs/42' }, open)
    expect(html.match(/<svg/g)).toHaveLength(1)
  })

  it('leaves out what the run does not name', () => {
    const { workflow_path: _path, ...bare } = run
    expect(menuHtml(run, open)).not.toContain('Open on GitHub')
    expect(menuHtml(bare, open)).not.toContain('Run workflow')
  })

  it('ends with what the page adds', () => {
    const html = renderToStaticMarkup(
      <RunMenuItems run={run} gate={open} onOpen={noop} close={noop} more={() => <a>Service logs</a>} />,
    )
    expect(html.indexOf('Service logs')).toBeGreaterThan(html.indexOf('Run workflow'))
  })

  it('greys out what the role cannot do and keeps the way to GitHub', () => {
    const html = menuHtml({ ...run, url: 'https://github.com/o/r/actions/runs/42' }, locked)
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>[^]*?Run workflow/)
    expect(html).toContain('href="https://github.com/o/r/actions/runs/42"')
  })
})

describe('RunActions', () => {
  it('sends nothing when it is shown, nor when a button is pressed: it asks first', () => {
    pageHtml(run)
    choicesOf('Run again').onSelect('rerun')
    choicesOf('Run again').onSelect('rerun-failed')
    pageHtml(going)
    press('Cancel run')
    expect(held.clear).toHaveBeenCalledTimes(3)
    expect(held.run).not.toHaveBeenCalled()
  })

  it('cannot start a workflow without a branch', () => {
    const { branch: _branch, ...loose } = run
    pageHtml(loose)
    expect(questionOf('Run workflow').disabled).toBe(true)
  })

  it('starts the workflow on the branch of the run once it is confirmed', () => {
    expect(pageHtml(run)).toContain('ci.yml')
    expect(held.run).not.toHaveBeenCalled()
    questionOf('Run workflow').onConfirm()
    expect(held.run.mock.calls.map(([path, body]) => [path, body])).toEqual([
      ['github/workflows/dispatch', { repo: 'o/r', workflow: 'ci.yml', ref: 'fix/cache', inputs: {} }],
    ])
  })

  it('leaves what GitHub said to its questions and has no note beside the buttons', () => {
    held.now.status = { kind: 'done', message: 'GitHub cancels ci.' }
    const html = pageHtml(run)
    expect(held.questions).toHaveLength(2)
    expect(held.questions.every((q) => q.status === held.now.status)).toBe(true)
    expect(html).not.toContain('banner')
  })
})

describe('RunConfirm', () => {
  it('names the run and what will happen in every question', () => {
    const titles = ['Run all jobs again?', 'Run the failed jobs again?', 'Cancel this run?']
    ASKS.forEach((ask, i) => {
      const html = askHtml(ask)
      expect(html).toContain(`<h2>${titles[i]}</h2>`)
      expect(html).toContain('of ci')
      expect(html).toContain('audit log')
    })
  })

  it('sends nothing before the question is confirmed, nor when it is answered with no', () => {
    const closed = vi.fn()
    for (const ask of ASKS) askHtml(ask, closed)
    expect(held.run).not.toHaveBeenCalled()
    for (const q of held.questions) q.onCancel()
    expect(closed).toHaveBeenCalledTimes(ASKS.length)
    expect(held.run).not.toHaveBeenCalled()
  })

  it('sends one request with the repository and the run once it is confirmed', () => {
    for (const ask of ASKS) askHtml(ask)
    for (const q of held.questions) q.onConfirm()
    expect(held.run.mock.calls.map(([path, body]) => [path, body])).toEqual([
      ['github/runs/rerun', { repo: 'o/r', run_id: 42 }],
      ['github/runs/rerun-failed', { repo: 'o/r', run_id: 42 }],
      ['github/runs/cancel', { repo: 'o/r', run_id: 42 }],
    ])
  })

  it('shows what GitHub answered on an error, in the question so that it can be sent again', () => {
    held.now.status = { kind: 'error', message: 'This run is too old to run again.' }
    for (const ask of ASKS) {
      const html = askHtml(ask)
      expect(html).toMatch(/role="alert"[^>]*>This run is too old to run again\./)
      expect(html).toContain('type="submit"')
    }
  })

  it('names the failed jobs that run again, and counts the rest of a long list', () => {
    const jobs = Array.from({ length: 7 }, (_, i) =>
      job({ id: i, name: `shard ${i}`, conclusion: 'failure' }),
    )
    const html = renderToStaticMarkup(
      <RunConfirm
        ask="rerun-failed"
        run={run}
        view={view(jobs, 'completed')}
        gh={{ busy: false, status: null, run: held.run }}
        onClose={noop}
      />,
    )
    expect(html).toContain('7 failed jobs')
    expect(html).toContain('shard 4')
    expect(html).not.toContain('shard 5')
    expect(html).toContain('and 2 more')
  })
})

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
): string =>
  renderToStaticMarkup(
    <PrButtons pr={pr} gate={gate} methods={methods} onApprove={noop} onMerge={noop} {...flags} />,
  )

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
    expect(prHtml(ready, open, undefined, { canMerge: false })).toMatch(
      /<button[^>]*disabled=""[^>]*>[^]*Merge/,
    )
  })

  it('disables both with the role reason when the role cannot act', () => {
    expect(prHtml(ready, locked).match(/disabled=""/g)).toHaveLength(2)
  })

  it('disables Merge when the repository allows no method', () => {
    expect(prHtml(ready, open, [])).toMatch(/<button[^>]*disabled=""[^>]*>[^]*Merge/)
  })
})

const prMenuHtml = (
  pr: Parameters<typeof PrButtons>[0]['pr'],
  gate: Gate,
  flags: Partial<Parameters<typeof PrMenuItems>[0]> = {},
): string =>
  renderToStaticMarkup(
    <PrMenuItems
      pr={pr}
      gate={gate}
      methods={['merge', 'squash']}
      onApprove={noop}
      onMerge={noop}
      href="https://github.com/o/r/pull/7"
      close={noop}
      {...flags}
    />,
  )

const notesOf = (html: string): string[] =>
  [...html.matchAll(/<p class="gh-note">([^<]*)<\/p>/g)].map(([, text]) => text ?? '')

describe('PrMenuItems', () => {
  const ready = { state: 'open' as const, draft: false, checks }

  it('holds everything the buttons do, one item for each way to merge, and the way to GitHub', () => {
    const html = prMenuHtml(ready, open)
    for (const item of ['Approve', 'Create a merge commit', 'Squash and merge', 'Open on GitHub'])
      expect(html).toContain(item)
    expect(html).not.toContain('disabled=""')
    expect(notesOf(html)).toEqual([])
  })

  it('greys out what is not allowed and says why where a finger can read it', () => {
    const html = prMenuHtml({ ...ready, draft: true }, open)
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>(?:(?!<button)[^])*Merge/)
    expect(notesOf(html)).toEqual(['The pull request is a draft: mark it ready for review first.'])
  })

  it('says one reason once when it stands for both', () => {
    const html = prMenuHtml(ready, locked)
    expect(html.match(/disabled=""/g)).toHaveLength(2)
    expect(notesOf(html)).toEqual(['Needs the maintainer role'])
  })

  it('leaves out approving while the server has it off, and ends with what the page adds', () => {
    const html = prMenuHtml(ready, open, { canApprove: false, more: () => <a>Service logs</a> })
    expect(html).not.toContain('Approve')
    expect(html.indexOf('Service logs')).toBeGreaterThan(html.indexOf('Open on GitHub'))
  })
})
