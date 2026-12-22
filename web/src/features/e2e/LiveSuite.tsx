import { useState } from 'react'
import { href, runHref, type TestsFocus } from '../../app/route'
import { plural } from '../../lib/format'
import { useMedia, useRoomForLists } from '../../lib/media'
import { Cell, Empty, Segmented, Stat, StatGrid } from '../../ui'
import { withPane, type RunRoute } from '../run/tabs'
import { LiveMachines } from './LiveMachines'
import { LiveSpecs } from './LiveSpecs'
import type { LiveMachine, LiveTotals, LiveView } from './liveView'
import './liveSuite.css'

type Kept = 'specs' | 'causes'

const sum = (values: readonly number[]): number => values.reduce((a, b) => a + b, 0)

const specsText = (machines: readonly LiveMachine[], over: boolean): { value: string; sub: string } => {
  const of = (pick: (m: LiveMachine) => number): number => sum(machines.map(pick))
  const ended = of((m) => m.specs.passed + m.specs.failed)
  const heard = machines.filter((m) => m.heard_at !== null || m.reported)
  const known = heard.length > 0 && heard.every((m) => m.planned !== null)
  const more = heard.length < machines.length ? '+' : ''
  const facts: [number, string][] = [
    [of((m) => m.specs.running), 'running now'],
    [of((m) => m.specs.not_run), 'not run'],
    [over ? of((m) => m.specs.left) : 0, 'did not end'],
    [of((m) => m.carried), 'by an earlier attempt'],
  ]
  const said = facts.filter(([n]) => n > 0).map(([n, what]) => `${n} ${what}`)
  return {
    value: known ? `${ended} of ${of((m) => m.planned ?? 0)}${more}` : String(ended),
    sub: said.slice(0, 2).join(', ') || (over ? 'every one it was given' : 'no spec runs now'),
  }
}

const NONE_YET = 'no test has ended yet'

const failedText = (t: LiveTotals): string => {
  if (t.whole === 0) return t.tests > 0 ? `of ${plural(t.tests, 'test')}` : NONE_YET
  const files = plural(t.whole, 'whole spec file')
  return t.failed === 0 ? files : `${plural(t.failed, 'test')} and ${files}`
}

const passedText = (t: LiveTotals): string => {
  if (t.blind > 0) return `${plural(t.blind, 'spec')} came without ${t.blind === 1 ? 'its' : 'their'} tests`
  return t.tests > 0 ? `of ${plural(t.tests, 'test')}, ${Math.round((100 * t.passed) / t.tests)}%` : NONE_YET
}

const flakyText = (t: LiveTotals): string => {
  if (t.unsure > 0) return `${plural(t.unsure, 'machine')} cannot tell`
  if (t.tests === 0) return NONE_YET
  return t.flaky > 0 ? 'passed on a retry' : 'no test needed a retry to pass'
}

const NO_TESTS = 'Not available: its specs came without a list of their tests.'

const Totals = ({ view, over, when }: { view: LiveView; over: boolean; when: string }) => {
  const t = view.totals
  const untold = t.tests === 0 && t.blind > 0
  const deaf = view.machines.length > 0 && view.machines.every((m) => m.flaky === null)
  const specs = specsText(view.machines, over)
  return (
    <div className="e2e-tiles">
      <StatGrid compact>
        <Stat
          id="live-failed"
          title={`Failed ${when}`}
          info="Tests that failed on their last attempt, and spec files that failed without a failed test. A test in a machine's report and in what came live counts once."
          value={String(t.failed + t.whole)}
          tone={t.failed + t.whole > 0 ? 'danger' : 'neutral'}
          sub={failedText(t)}
        />
        <Stat
          id="live-flaky"
          title={`Flaky ${when}`}
          info="Tests that failed and then passed on a retry of this run."
          {...(untold || deaf
            ? { off: untold ? NO_TESTS : 'Not available: a JUnit file does not tell which tests are flaky.' }
            : {
                value: String(t.flaky),
                tone: t.flaky > 0 ? ('warn' as const) : ('neutral' as const),
                sub: flakyText(t),
              })}
        />
        <Stat
          id="live-passed"
          title={`Passed ${when}`}
          info="Tests that passed on their first attempt, of every test that a spec which ended told."
          {...(untold ? { off: NO_TESTS } : { value: String(t.passed), sub: passedText(t) })}
        />
        <Stat
          id="live-done"
          title={`Specs ended ${when}`}
          info="Spec files that ended, of those the machines were given. A plus sign means that a machine nobody heard from yet can add more. A spec that was not run does not count as ended."
          value={specs.value}
          sub={specs.sub}
        />
      </StatGrid>
    </div>
  )
}

const atWork = (m: LiveMachine): boolean => m.heard_at !== null && !m.ended && !m.over

const machinesText = (machines: readonly LiveMachine[]): string => {
  const busy = machines.filter(atWork).length
  return busy > 0 ? `${busy} of ${machines.length} at work` : plural(machines.length, 'machine')
}

const hiddenText = ({ specs, tests }: LiveView['hidden']): string =>
  [
    specs > 0 ? `${plural(specs, 'more spec')} that ended earlier` : '',
    tests > 0 ? plural(tests, 'more failed or flaky test') : '',
  ]
    .filter(Boolean)
    .join(' and ')

const Nothing = ({ kept, over }: { kept: Kept; over: boolean }) => {
  if (kept === 'causes')
    return (
      <Empty title={over ? 'Nothing failed while it ran' : 'Nothing failed so far'}>
        {over
          ? 'No failed or flaky test came while this run went.'
          : 'A failed or flaky test shows up here as soon as its spec ends.'}
      </Empty>
    )
  return (
    <Empty title={over ? 'No spec ended while it ran' : 'No spec has ended yet'}>
      {over
        ? 'The sampler of this run sent no result.'
        : 'Each spec shows up here as it ends, with its failed and flaky tests.'}
    </Empty>
  )
}

/** A browser suite while its run goes: the totals so far, each machine with the spec it runs, and every spec that ended with its failed and flaky tests, newest first. Once the run is over it says what came while it ran. */
export const LiveSuite = ({
  view,
  over,
  route,
  focus,
  onFocus,
}: {
  view: LiveView
  over: boolean
  route: RunRoute
  focus: TestsFocus
  onFocus: (next: TestsFocus) => void
}) => {
  const room = useRoomForLists(44)
  const narrow = useMedia('(max-width: 60rem)')
  const bad = view.specs.filter((s) => s.outcome === 'failed' || s.tests.length > 0)
  const [first] = useState<Kept>(bad.length > 0 ? 'causes' : 'specs')
  const kept: Kept = focus.view === 'causes' || focus.view === 'specs' ? focus.view : first
  const shown = kept === 'causes' ? bad : view.specs
  const when = over ? 'while it ran' : 'so far'
  const hidden = hiddenText(kept === 'causes' ? { specs: 0, tests: view.hidden.tests } : view.hidden)
  return (
    <>
      <Totals view={view} over={over} when={when} />
      <p className="visually-hidden" role="status">
        {`${plural(view.totals.failed + view.totals.whole, 'failure')} ${when}`}
      </p>
      <div className={`panel-frame${room ? '' : ' is-whole'} live-frame`}>
        <Cell
          id="live-specs"
          size={room || narrow ? 'fill' : 'grow'}
          body="list"
          scroll
          title={`Specs ${when}`}
          meta={plural(shown.length, 'spec')}
          info="Every spec file that ended, the newest first, with its failed and flaky tests under it. Failed keeps only the files that have one. A test opens with its errors, steps and screenshots once the report of its machine is here."
          actions={
            <Segmented<Kept>
              label="Specs to list"
              value={kept}
              options={[
                { value: 'specs', label: 'All' },
                { value: 'causes', label: 'Failed' },
              ]}
              onChange={(v) => {
                document.querySelector('#live-specs > .cell-body')?.scrollTo({ top: 0 })
                onFocus({ ...focus, view: v })
              }}
            />
          }
        >
          {shown.length > 0 ? (
            <LiveSpecs
              specs={shown}
              newest={view.specs[0]?.at ?? 0}
              to={{
                test: (id) => runHref(route, { tab: 'tests', tests: { ...focus, test: id } }),
                log: (job) => href(withPane(route, job, 'logs')),
                pending: over
                  ? 'No report has it, so its error is not known here.'
                  : 'It opens once the report of its machine is here.',
              }}
            />
          ) : (
            <Nothing kept={kept} over={over} />
          )}
          {hidden ? <p className="e2e-more muted">{hidden} are not listed.</p> : null}
        </Cell>
        <Cell
          id="live-machines"
          size={room ? 'fill' : 'grow'}
          body="list"
          scroll
          title="Machines"
          meta={machinesText(view.machines)}
          info="One row for each job that runs a part of the suite. Its bar has the spec files that failed, passed, were not run, run now and are left. When the report of a machine arrives it takes the place of what came live."
        >
          <LiveMachines machines={view.machines} over={over} />
        </Cell>
      </div>
    </>
  )
}
