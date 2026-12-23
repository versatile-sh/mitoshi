import { memo, useState } from 'react'
import { useConfig } from '../../app/config'
import { plural } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { Button, RelativeTime, Table, Td, Th } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { suiteOf, titleOf } from './derive'
import type { LiveSpec, LiveTrouble } from './liveResults'
import { cutRows, isSameSpec, MAX_ROWS, rowsIn, sizeOf, STEP } from './liveRows'
import type { LiveView } from './liveView'
import { OutcomeIcon, PicturesMark, RowName, Took } from './parts'

/** Where the rows of the live list lead, and what a test says that no report has yet. */
export type Links = { test: (id: string) => string; log: (job: number) => string; pending: string }

const attemptsOf = (t: LiveTrouble): string => (t.retries ? plural(t.retries + 1, 'attempt') : '')

const TestRow = ({ test: t, to }: { test: LiveTrouble; to: Links }) => {
  const suite = suiteOf(t)
  const about = [t.project, attemptsOf(t)].filter(Boolean)
  return (
    <tr>
      <Td label="Test">
        <span className="dt-cell live-test">
          <OutcomeIcon outcome={t.outcome} />
          <RowName
            to={t.test === null ? null : to.test(t.test)}
            {...(suite ? { lead: suite } : {})}
            trail={about.join(', ')}
            sub={[suite, ...about].filter(Boolean).join(' · ')}
            tip={
              <span className="ln-tip">
                <span>{t.title_path.join(' › ')}</span>
                <span className="ln-tip-meta">{t.test === null ? to.pending : about.join(' · ')}</span>
              </span>
            }
          >
            {titleOf(t)}
          </RowName>
          <PicturesMark count={t.pictures ?? 0} />
        </span>
      </Td>
      <Td label="Ran on" className="live-opt-where">
        <ClipText className="ln-quiet">{about.join(', ')}</ClipText>
      </Td>
      <Td label="Duration" className="col-num mono">
        <Took value={t.duration_ms} />
      </Td>
      <Td label="Ended" className="live-opt-ended" />
    </tr>
  )
}

const WholeRow = ({ job, to }: { job: number; to: Links }) => (
  <tr>
    <Td label="Test">
      <span className="dt-cell live-test">
        <OutcomeIcon outcome="failed" />
        <RowName
          to={job > 0 ? to.log(job) : null}
          tip="No test of this file is the reason. The log of its job tells more."
          sub="Read the log of its job"
        >
          The file failed as a whole
        </RowName>
      </span>
    </Td>
    <Td label="Ran on" className="live-opt-where" />
    <Td label="Duration" />
    <Td label="Ended" className="live-opt-ended" />
  </tr>
)

const Ended = ({ spec: s, now }: { spec: LiveSpec; now: number }) => {
  if (s.from_attempt > 0) return `attempt ${s.from_attempt}`
  return s.at === null ? '–' : <RelativeTime at={new Date(s.at).toISOString()} now={now} short />
}

type SpecProps = { spec: LiveSpec; now: number; to: Links }

const SpecGroup = ({ spec: s, now, to }: SpecProps) => (
  <tbody>
    <tr>
      <Td label="Spec">
        <span className="dt-cell">
          <OutcomeIcon outcome={s.outcome} />
          <RowName to={null} tip={s.spec} sub={s.machine}>
            {s.spec}
          </RowName>
        </span>
      </Td>
      <Td label="Ran on" className="live-opt-where">
        <ClipText className="ln-quiet">{s.machine}</ClipText>
      </Td>
      <Td label="Duration" className="col-num mono">
        {s.from_attempt > 0 || s.outcome === 'not_run' ? '–' : <Took value={s.duration_ms} />}
      </Td>
      <Td label="Ended" className="col-num mono live-opt-ended">
        <Ended spec={s} now={now} />
      </Td>
    </tr>
    {s.whole ? <WholeRow job={s.job} to={to} /> : null}
    {s.tests.map((t) => (
      <TestRow key={t.key} test={t} to={to} />
    ))}
  </tbody>
)

const isSameGroup = (a: SpecProps, b: SpecProps): boolean =>
  a.now === b.now && a.to === b.to && isSameSpec(a.spec, b.spec)

const KeptGroup = memo(SpecGroup, isSameGroup)

/** Says how many results a list leaves out, and nothing when it has them all. */
export const NotListed = ({ specs, tests }: LiveView['hidden']) => {
  const left = [
    specs > 0 ? `${plural(specs, 'more spec')} that ended earlier` : '',
    tests > 0 ? plural(tests, 'more failed or flaky test') : '',
  ].filter(Boolean)
  if (left.length === 0) return null
  return (
    <p className="e2e-more muted">
      {left.join(' and ')} {specs + tests === 1 ? 'is' : 'are'} not listed.
    </p>
  )
}

/** The spec files that ended, newest first, each with its failed and flaky tests under it; a test opens once a report has it. It starts with `first` rows, the page holds at most `MAX_ROWS`, and `hidden` is what the server left out. The sample run is always as old as `newest`, the moment its last spec ended. */
export const LiveSpecs = ({
  specs,
  hidden,
  newest,
  to,
  first = STEP,
}: {
  specs: readonly LiveSpec[]
  hidden: LiveView['hidden']
  newest: number
  to: Links
  first?: number
}) => {
  const demo = useConfig().mode === 'demo'
  const tick = useNow(demo ? null : RELATIVE_TICK_MS)
  const now = demo ? newest + RELATIVE_TICK_MS : tick
  const total = rowsIn(specs)
  const [older, setOlder] = useState(Math.max(0, total - first))
  const size = sizeOf(total, older, first)
  const { specs: shown, left } = cutRows(specs, size)
  const next = Math.min(STEP, MAX_ROWS - size, left.rows)
  return (
    <>
      <Table className="ln-table e2e-table live-specs" label="Spec files that ended, newest first" sticky>
        <thead>
          <tr>
            <Th>Spec</Th>
            <Th className="live-w-where live-opt-where">Ran on</Th>
            <Th num className="e2e-w-num">
              Duration
            </Th>
            <Th num className="e2e-w-tight live-opt-ended">
              Ended
            </Th>
          </tr>
        </thead>
        {shown.map((s) => (
          <KeptGroup key={s.key} spec={s} now={now} to={to} />
        ))}
      </Table>
      {next > 0 ? (
        <p className="e2e-more">
          <Button variant="ghost" onClick={() => setOlder(Math.max(0, total - size - STEP))}>
            Show {next} more of {plural(left.rows, 'row')}
          </Button>
        </p>
      ) : null}
      <NotListed
        specs={hidden.specs + (next > 0 ? 0 : left.specs)}
        tests={hidden.tests + (next > 0 ? 0 : left.tests)}
      />
    </>
  )
}
