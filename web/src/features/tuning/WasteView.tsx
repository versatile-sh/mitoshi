import { useMemo, useState } from 'react'
import type { PerformanceRoute } from '../../app/performance'
import { href, runHref } from '../../app/route'
import { duration, pct, plural } from '../../lib/format'
import { Cell, ClipLink, RouteLink, Segmented, Skeleton, Table, Td, Th, useFirstLoad } from '../../ui'
import { money } from '../cost/derive'
import { ClipText } from '../fleet/ClipText'
import { NothingInRange } from '../onboarding/empty'
import { CsvLink } from '../performance/CsvLink'
import { Evidence } from '../performance/Evidence'
import { inScope, lossKinds, placeOf, stillReading, type Loss, type LossKind } from './report'
import { tuningCsv, type TuningRead } from './tuningApi'

type TuningRoute = Extract<PerformanceRoute, { name: 'tuning' }>

const names: Record<LossKind, { short: string; title: string; why: string; none: string }> = {
  superseded: {
    short: 'Overtaken',
    title: 'Overtaken by a newer commit',
    why: 'Runs that kept going after a newer commit of the same branch had started its own. A concurrency group cancels them.',
    none: 'No run kept going after a newer commit of its branch had started another.',
  },
  retries: {
    short: 'Retries',
    title: 'Run again',
    why: 'The time of later attempts of a run: every attempt after the first one.',
    none: 'No run was started again.',
  },
  docs: {
    short: 'Docs only',
    title: 'Documentation only',
    why: 'Full runs for pull requests that changed nothing but documentation. A path filter skips them.',
    none: 'No full run was for documentation alone.',
  },
  repeated: {
    short: 'Repeated',
    title: 'Repeated in many jobs',
    why: 'The same step in several jobs of one run: every copy but one. A cache or an artifact can share what it makes.',
    none: 'No step was repeated in many jobs of a run.',
  },
  preparation: {
    short: 'Preparation',
    title: 'Getting ready',
    why: 'Checkout, tool setup, caches and installs, shown where they take at least a quarter of the runner time.',
    none: 'No workflow spends a quarter of its time getting ready.',
  },
}

const order = [...lossKinds]

const Rows = ({ rows }: { rows: Loss[] }) => (
  <Table label="Runner time that bought nothing" className="tn-waste" density="tight" sticky stack>
    <thead>
      <tr>
        <th scope="col">Where</th>
        <th scope="col">Why</th>
        <Th num tip="How many of the runs that were read it happened in.">
          Runs
        </Th>
        <Th num>Runner time</Th>
        <Th num tip="Of the runner time of its workflow.">
          Share
        </Th>
        <Th num>Cost</Th>
        <th scope="col">Newest run</th>
      </tr>
    </thead>
    <tbody>
      {rows.map((l) => {
        const run = l.examples[0]
        return (
          <tr key={`${l.kind}/${l.repo}/${l.workflow}/${l.step}`}>
            <Td className="col-main">
              <span className="pf-name">
                <ClipText className="dt-name">{l.step || placeOf(l)}</ClipText>
                {l.step ? <span className="pf-sub clip">{placeOf(l)}</span> : null}
              </span>
            </Td>
            <Td className="col-text" label="Why">
              <ClipText tip={names[l.kind].why}>{names[l.kind].title}</ClipText>
            </Td>
            <Td className="col-num mono" label="Runs">
              {l.runs} of {l.of}
            </Td>
            <Td className="col-num mono" label="Runner time">
              {duration(l.runnerS)}
            </Td>
            <Td className="col-num mono" label="Share">
              {pct(l.pct, 1)}
            </Td>
            <Td className="col-num mono" label="Cost">
              {money(l.costMicros)}
            </Td>
            <Td label="Newest run">
              {run ? (
                <ClipLink
                  className="row-link"
                  to={runHref(run)}
                  tip={`Open the newest of the ${plural(l.runs, 'run')} it happened in`}
                >
                  Open the run
                </ClipLink>
              ) : (
                <span className="muted">n/a</span>
              )}
            </Td>
          </tr>
        )
      })}
    </tbody>
  </Table>
)

/** The runner time that bought nothing, by why, with a run to look at for each. */
export const WasteView = ({
  route,
  tuning,
  lines,
}: {
  route: TuningRoute
  tuning: TuningRead
  lines: string[]
}) => {
  const { data, isLoading, arg } = tuning
  const first = useFirstLoad(isLoading, data !== undefined)
  const [kind, setKind] = useState<LossKind | 'all'>('all')
  const all = useMemo(
    () => (data?.losses ?? []).filter(inScope({ repo: route.only, workflow: route.workflow })),
    [data, route.only, route.workflow],
  )
  const rows = kind === 'all' ? all : all.filter((l) => l.kind === kind)
  const count = (k: LossKind): number => all.filter((l) => l.kind === k).length
  return (
    <Cell
      id="tuning-waste"
      title="Runner time that bought nothing"
      span="full"
      size="fill"
      info="What a change would have saved in the range, at the rate of the runs that were read. A step can be in two rows, once as repeated and once as preparation, so the rows are not a sum."
      data={rows}
      actions={
        <>
          <Segmented
            label="Why"
            value={kind}
            options={[
              { value: 'all' as const, label: `All ${all.length}` },
              ...order.map((k) => ({ value: k, label: `${names[k].short} ${count(k)}` })),
            ]}
            onChange={setKind}
          />
          <CsvLink to={tuningCsv(arg, 'losses')} part />
        </>
      }
    >
      {first || !data || (rows.length === 0 && stillReading(data) > 0) ? (
        <Skeleton lines={8} />
      ) : rows.length === 0 ? (
        <NothingInRange
          title="Nothing found"
          why={
            kind === 'all'
              ? 'No run was overtaken, started again or repeated work in this range.'
              : names[kind].none
          }
        />
      ) : (
        <div className="pf-slot">
          <Rows rows={rows} />
          {kind === 'all' ? null : <p className="pf-note">{names[kind].why}</p>}
          <p className="pf-note">
            The changes that win this time back, with the YAML to paste, are under{' '}
            <RouteLink
              className="goes"
              to={href({ name: 'tuning', ...(route.only ? { only: route.only } : {}) })}
            >
              Next changes
            </RouteLink>
            .
          </p>
          <Evidence lines={lines} />
        </div>
      )}
    </Cell>
  )
}
