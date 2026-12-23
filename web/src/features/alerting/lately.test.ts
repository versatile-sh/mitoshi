import { describe, expect, it } from 'vite-plus/test'
import type { RunSummary } from '../../model/types'
import { firedRules, messageAnswer, messageRun, messageTitle } from './lately'
import type { AlertingView, Effect } from './types'

const run = (id: number, title: string): RunSummary => ({
  provider: 'github',
  repo: 'acme/shop',
  id,
  attempt: 1,
  number: id,
  workflow: 'ci',
  branch: 'main',
  event: 'push',
  title,
  actor: 'dev',
  url: '',
  status: 'completed',
  conclusion: 'failure',
  created_at: '2026-12-18T12:00:00Z',
  duration_s: 60,
  findings: 1,
  jobs_done: 1,
  jobs_total: 1,
})

const rule = (id: string, enabled = true) => ({
  id,
  title: `Rule ${id}`,
  severity: 'high',
  action: '',
  scope: 'job' as const,
  when: [],
  enabled,
  yaml: '',
})

const view: AlertingView = {
  config_file: '',
  sampler: false,
  detectors: [],
  rules: [rule('OLD'), rule('OFTEN'), rule('ONCE', false), rule('QUIET')],
  external: [],
  sinks: [],
}

const effect: Effect = {
  runs: [run(3, 'Fix the cart'), run(2, 'Add a page'), run(1, 'Start')],
  pending: 0,
  failed: 0,
  detectors: { OLD: [0, 0, 2], OFTEN: [1, 1, null], ONCE: [1, 0, 0], QUIET: [0, null, 0] },
}

describe('the rules that fired', () => {
  it('start with the one that did it last, then the one that did it most', () => {
    expect(firedRules(view, effect).map((r) => [r.id, r.sum.flagged, r.last.id])).toEqual([
      ['OFTEN', 2, 3],
      ['ONCE', 1, 3],
      ['OLD', 1, 1],
    ])
  })

  it('say which one is switched off', () => {
    expect(
      firedRules(view, effect)
        .filter((r) => !r.enabled)
        .map((r) => r.id),
    ).toEqual(['ONCE'])
  })
})

describe('a message that was sent', () => {
  const about = { repo: 'acme/shop', run_id: 2, workflow: 'ci' }

  it('names its run by the title, or by its workflow while the page does not know the run', () => {
    expect(messageRun(about, effect.runs)).toBe('Add a page')
    expect(messageRun({ ...about, run_id: 9 }, effect.runs)).toBe('ci in acme/shop')
    expect(messageRun({ repo: '', run_id: 0 }, effect.runs)).toBe('')
  })

  it('says what happened, also for a word it does not know', () => {
    expect(messageTitle({ event: 'resolve' })).toBe('The workflow is green again')
    expect(messageTitle({ event: 'new_event' })).toBe('new_event')
  })

  it('says what came back, and how often it was tried when once was not enough', () => {
    const sent = { outcome: 'sent' as const, status: 200, ms: 184, tries: 1 }
    expect(messageAnswer(sent)).toBe('answered 200 in 184 ms')
    expect(messageAnswer({ ...sent, outcome: 'failed', error: 'the endpoint answered 502', tries: 4 })).toBe(
      'failed: the endpoint answered 502, after 4 tries',
    )
    expect(messageAnswer({ ...sent, outcome: 'dropped' })).toBe('not sent')
  })
})
