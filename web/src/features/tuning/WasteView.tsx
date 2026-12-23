import { useMemo, useState } from 'react'
import type { PerformanceRoute } from '../../app/performance'
import { href, runHref } from '../../app/route'
import { count, duration, microUsd, plural, sharePct } from '../../lib/format'
import { Cell, RepoName, RouteLink, Segmented, Skeleton, Tip, useFirstLoad } from '../../ui'
import { OpenRow } from '../fleet/OpenRow'
import { CsvLink } from '../performance/CsvLink'
import { Evidence } from '../performance/Evidence'
import { NothingFound } from '../performance/NothingFound'
import { readsLine, seenJobs } from '../performance/reads'
import { isWithoutFile, NoFile } from './NoFile'
import { inScope, lossKinds, stepName, stillReading, type Loss, type LossKind } from './report'
import { tuningCsv, type TuningRead } from './tuningApi'

type TuningRoute = Extract<PerformanceRoute, { name: 'tuning' }>

const names: Record<LossKind, { short: string; title: string; why: string; none: string }> = {
  superseded: {
    short: 'Overtaken',
    title: 'Overtaken by a newer commit',
    why: 'Runs that kept going after a newer commit of the same branch had started its own. A concurrency group cancels them.',
    none: 'No run was overtaken by a newer commit',
  },
  retries: {
    short: 'Retries',
    title: 'Run again',
    why: 'The time of later attempts of a run: every attempt after the first one.',
    none: 'No run was started again',
  },
  docs: {
    short: 'Docs only',
    title: 'Documentation only',
    why: 'Full runs for pull requests that changed nothing but documentation. A path filter skips them.',
    none: 'No full run was for documentation alone',
  },
  repeated: {
    short: 'Repeated',
    title: 'Repeated in many jobs',
    why: 'The same step in several jobs of one run: every copy but one. A cache or an artifact can share what it makes.',
    none: 'No step was repeated in many jobs of a run',
  },
  preparation: {
    short: 'Preparation',
    title: 'Getting ready',
    why: 'Checkout, tool setup, caches and installs, shown where they take at least a quarter of the machine time.',
    none: 'No workflow spends a quarter of its time getting ready',
  },
}

const LISTED =
  'Listed here are runs that a newer commit overtook, later attempts of a run, full runs for documentation alone, steps repeated in many jobs and long preparation.'

const order = [...lossKinds]

const columns = [
  { key: 'runs', name: 'Runs', tip: 'How many of the runs that were read it happened in.' },
  {
    key: 'time',
    name: 'Machine time',
    tip: 'The time of all runners added up that a change would have given back in the range.',
  },
  { key: 'share', name: 'Share', tip: 'Of the machine time of its workflow.' },
  { key: 'cost', name: 'Cost', tip: 'Every job rounded up to a full minute, at the prices set in Mitoshi.' },
] as const

const valueOf: Record<(typeof columns)[number]['key'], (l: Loss) => string> = {
  runs: (l) => `${count(l.runs)} of ${count(l.of)}`,
  time: (l) => duration(l.runnerS),
  share: (l) => sharePct(l.pct),
  cost: (l) => microUsd(l.costMicros),
}

const lossKey = (l: Loss): string => `${l.kind}/${l.repo}/${l.workflow}/${l.step}`

const LossItem = ({ l }: { l: Loss }) => {
  const [newest] = l.examples
  return (
    <OpenRow
      className="tn-item"
      context={href({ name: 'repo', repo: l.repo, tab: 'workflows', workflow: l.workflow })}
      head={
        <span className="tn-what">
          <span className="tn-title clip">
            {l.step ? (
              stepName(l.step)
            ) : (
              <>
                <RepoName repo={l.repo} /> · {l.workflow}
              </>
            )}
          </span>
          <span className="tn-place clip">
            {names[l.kind].title}
            {l.step ? (
              <>
                {' '}
                · <RepoName repo={l.repo} /> · {l.workflow}
              </>
            ) : null}
          </span>
        </span>
      }
      figures={
        <span className="tn-figures is-waste mono">
          {columns.map(({ key, name }) => (
            <span key={key} className="tn-figure">
              {valueOf[key](l)}
              <span className="tn-unit">{name.toLowerCase()}</span>
            </span>
          ))}
        </span>
      }
    >
      <div className="open-row is-single">
        <dl className="open-said">
          <dt>Why</dt>
          <dd>{names[l.kind].why}</dd>
          <dt>Seen in</dt>
          <dd>{`${plural(l.jobs, 'job')} of ${plural(l.runs, 'run')}`}</dd>
          {newest ? (
            <dd>
              <RouteLink className="open-leave" to={runHref(newest)}>
                Open the newest run
              </RouteLink>
            </dd>
          ) : null}
        </dl>
      </div>
    </OpenRow>
  )
}

const Rows = ({ rows }: { rows: readonly Loss[] }) => (
  <div className="tn-changes">
    <div className="tn-cols">
      <span>Where</span>
      <span className="tn-figures is-waste">
        {columns.map(({ key, name, tip }) => (
          <Tip key={key} tip={tip}>
            {name}
          </Tip>
        ))}
      </span>
    </div>
    <ul className="open-list">
      {rows.map((l) => (
        <LossItem key={lossKey(l)} l={l} />
      ))}
    </ul>
  </div>
)

/** The machine time that bought nothing, by why, with a run to look at for each. */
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
  const ofKind = (k: LossKind): number => all.filter((l) => l.kind === k).length
  const noFile = isWithoutFile(route.workflow)
  const told = data !== undefined && !noFile && (all.length > 0 || data.coverage.analysed > 0)
  const counted = (name: string, n: number): string => (told ? `${name} ${count(n)}` : name)
  return (
    <Cell
      id="tuning-waste"
      title="Machine time that bought nothing"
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
              { value: 'all' as const, label: counted('All', all.length) },
              ...order.map((k) => ({ value: k, label: counted(names[k].short, ofKind(k)) })),
            ]}
            onChange={setKind}
          />
          <CsvLink to={tuningCsv(arg, 'losses')} part />
        </>
      }
    >
      {first || !data || (rows.length === 0 && stillReading(data) > 0) ? (
        <Skeleton lines={8} />
      ) : noFile ? (
        <NoFile />
      ) : rows.length === 0 ? (
        <NothingFound
          title={kind === 'all' ? 'No machine time was lost' : names[kind].none}
          why={kind === 'all' ? LISTED : names[kind].why}
          seen={seenJobs(
            data.coverage,
            readsLine(data.reads),
            kind === 'all' || kind === 'docs' ? readsLine(data.pullReads) : '',
          )}
        />
      ) : (
        <div className="pf-slot">
          <Rows rows={rows} />
          <Evidence lines={lines} />
        </div>
      )}
    </Cell>
  )
}
