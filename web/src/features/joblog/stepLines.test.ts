import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vite-plus/test'
import type { Conclusion, StepView } from '../../model/types'
import { cutSteps } from './stepLines'

type SplitCase = { name: string; skipped?: number; steps: string[]; log: string[]; want: string[] }

const CASES: SplitCase[] = JSON.parse(
  readFileSync(new URL('../../../../internal/diag/testdata/steps.json', import.meta.url), 'utf8'),
)

const STEP = /^(\d+) (success|failure|skipped) (?:(\d+)-(\d+)|-) (.+)$/

const ENDINGS: ReadonlyMap<string | undefined, Conclusion> = new Map([
  ['failure', 'failure'],
  ['skipped', 'skipped'],
])

const at = (second: string): string => `2026-12-01T10:00:${second.padStart(2, '0')}`

const stepOf = (line: string): StepView => {
  const [, number, ending, from, to, name = ''] = STEP.exec(line) ?? []
  return {
    number: Number(number),
    name,
    status: 'completed',
    conclusion: ENDINGS.get(ending) ?? 'success',
    duration_s: 1,
    pct_of_job: 1,
    kind: 'other',
    ...(from && to ? { started_at: `${at(from)}.3Z`, completed_at: `${at(to)}.9Z` } : {}),
  }
}

const cut = ({ log, steps, skipped = 0 }: SplitCase) => {
  const rows = log.map((l) => l.slice(l.indexOf(' ') + 1))
  const times = log.map((l) => (l.startsWith('- ') ? '' : at(l.slice(0, l.indexOf(' ')))))
  return cutSteps(rows, times, steps.map(stepOf), skipped > 0)
}

describe('cutSteps', () => {
  it.each(CASES.map((c) => [c.name, c] as const))('agrees with the server: %s', (_, c) => {
    const skipped = c.skipped ?? 0
    expect(
      cut(c).map(({ step, from, to }) => `${step?.number}: ${skipped + from + 1}-${skipped + to}`),
    ).toEqual(c.want)
  })

  describe('when the steps are not known', () => {
    it('names the parts by their commands', () => {
      const [first] = CASES
      expect(first && cut({ ...first, steps: [] }).map((c) => `${c.title}: ${c.from + 1}-${c.to}`)).toEqual([
        'Set up job: 1-4',
        'actions/checkout@v7: 5-10',
        'go build ./cmd/vtc: 11-14',
        'Clean up: 15-16',
        'Complete job: 17-17',
      ])
    })
  })
})
