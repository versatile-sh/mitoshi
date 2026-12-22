import { runHref } from '../app/route'
import { plural } from '../lib/format'
import { RouteLink, Table, Td, Th } from '../ui'
import { ms } from '../features/e2e/derive'
import '../features/e2e/e2e.css'
import '../features/e2e/liveSuite.css'
import { OutcomeIcon, RowName } from '../features/e2e/parts'
import { ClipText } from '../features/fleet/ClipText'
import type { E2ELive, E2ELiveState, E2ELiveSuite, E2ELiveTest, E2ERunResult } from './guards'
import './genui.css'

const doing: Record<E2ELiveState, string> = {
  running: 'A spec runs',
  no_result_yet: 'No result yet, they may come all at once',
  between_specs: 'Waiting for the next spec',
  silent: 'Its sampler went silent',
  ended: 'Suite ended, waiting for its report',
  reported: 'Its report is here',
}

const doingText = (s: E2ELiveSuite, going: boolean): string => {
  if (!going)
    return s.state === 'ended' ? 'Suite ended and left no report' : 'The job ended before its suite did'
  if (s.state === 'running' && s.running) return `Runs ${s.running}`
  if (s.state === 'between_specs' && s.specs.done === s.specs.total) return 'Every spec of it ended'
  return doing[s.state]
}

const nameOf = (s: E2ELiveSuite): string => {
  if (!s.shard) return `Job ${s.job_id}`
  return s.shards ? `Shard ${s.shard} of ${s.shards}` : `Shard ${s.shard}`
}

const specsText = ({ specs: s }: E2ELiveSuite): string => {
  const ended = s.done - s.not_run
  return s.total === null ? plural(ended, 'spec') : `${ended} of ${plural(s.total, 'spec')}`
}

const Machine = ({ suite: s, to, going }: { suite: E2ELiveSuite; to: string; going: boolean }) => (
  <li className="live-machine">
    <span className="live-line">
      <RouteLink to={to}>{nameOf(s)}</RouteLink>
      <span className="live-count mono">{specsText(s)}</span>
    </span>
    <span className="live-line">
      <ClipText>{doingText(s, going)}</ClipText>
      <span className="live-bad">
        {s.tests.failed > 0 ? <span className="is-danger">{s.tests.failed} failed</span> : null}
        {s.tests.flaky ? <span className="is-warn">{s.tests.flaky} flaky</span> : null}
        {s.specs.not_run > 0 ? <span>{s.specs.not_run} not run</span> : null}
      </span>
    </span>
  </li>
)

const TestRow = ({ test: t }: { test: E2ELiveTest }) => {
  const titles = t.title.split(' › ')
  const suite = titles.slice(0, -1).join(' › ')
  const place = [t.spec, t.project].filter(Boolean)
  return (
    <tr>
      <Td label="Test">
        <span className="dt-cell">
          <OutcomeIcon outcome={t.outcome} />
          <RowName
            to={undefined}
            tip={[t.title, ...place].filter(Boolean).join(' · ')}
            {...(suite && !t.whole_spec ? { lead: suite } : {})}
            trail={place.join(' · ')}
            sub={place.join(' · ')}
          >
            {t.whole_spec ? 'The file failed as a whole' : titles.at(-1)}
          </RowName>
        </span>
      </Td>
      <Td label="Duration" className="col-num mono">
        {t.whole_spec ? '–' : ms(t.duration_ms)}
      </Td>
    </tr>
  )
}

const Tests = ({ tests, when }: { tests: readonly E2ELiveTest[]; when: string }) => (
  <Table className="ln-table e2e-table" label={`Failed and flaky tests ${when}, newest first`} sticky>
    <thead>
      <tr>
        <Th>Test</Th>
        <Th num className="e2e-w-num">
          Duration
        </Th>
      </tr>
    </thead>
    <tbody>
      {tests.map((t, i) => (
        <TestRow key={i} test={t} />
      ))}
    </tbody>
  </Table>
)

/** What the machines of a browser suite sent while their run went: one row each, then the failed and flaky tests that no report has. It is a snapshot, so nothing in it counts on. */
export const E2ELiveView = ({ data, live }: { data: E2ERunResult; live: E2ELive }) => {
  const going = data.in_progress === true
  const when = going ? 'so far' : 'while it ran'
  const ref = { repo: data.repo, id: data.run_id, attempt: data.run_attempt }
  const tests = live.tests ?? []
  return (
    <>
      <p className="genui-compare-head">
        <RouteLink to={runHref(ref, { tab: 'tests' })}>Browser tests {when}</RouteLink>
        <span className="muted">{going ? 'The run still goes' : 'No report has them'}</span>
      </p>
      <ul className="live-machines">
        {live.suites.map((s) => (
          <Machine
            key={s.job_id}
            suite={s}
            to={runHref(ref, { tab: 'jobs', job: s.job_id, pane: 'tests' })}
            going={going}
          />
        ))}
      </ul>
      {live.suites_more ? (
        <p className="muted genui-caption">{plural(live.suites_more, 'more machine')} not listed.</p>
      ) : null}
      {tests.length > 0 ? <Tests tests={tests} when={when} /> : null}
      {live.truncated ? (
        <p className="muted genui-caption">More failed or flaky tests are not listed.</p>
      ) : null}
    </>
  )
}
