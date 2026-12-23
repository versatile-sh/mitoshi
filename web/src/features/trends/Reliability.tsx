import { useMemo } from 'react'
import { dateTime, duration, pct, plural } from '../../lib/format'
import { useNow } from '../../lib/now'
import { outOf } from '../../lib/rates'
import type { RunSummary } from '../../model/types'
import { Cell, Empty, Meter, RelativeTime, Table, Th } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { defaultHealth, flakyOf, MIN_EPISODES, redEpisodes, timeToGreen, wasteOf } from './ci'
import { MIN_FINISHED } from './compare'

const PERIODS = 20

type Fact = { label: string; value: string; sub: string; tone?: 'ok' | 'danger' }

const Facts = ({ items }: { items: Fact[] }) => (
  <dl className="tr-facts">
    {items.map((f) => (
      <div key={f.label} className="tr-fact">
        <dt>{f.label}</dt>
        <dd className={`mono${f.tone ? ` tone-${f.tone}` : ''}`}>{f.value}</dd>
        <dd className="tr-fact-sub">{f.sub}</dd>
      </div>
    ))}
  </dl>
)

const stateOf = (red: boolean | null, since: number | null): Fact => {
  const label = 'State now'
  if (red === null) return { label, value: '–', sub: 'no finished run' }
  if (!red) return { label, value: 'Passing', tone: 'ok', sub: 'the last run of each workflow passed' }
  return { label, value: 'Failing', tone: 'danger', sub: since === null ? '' : `since ${dateTime(since)}` }
}

const recoveryOf = ({ runs, closed, open, medianS, enough }: ReturnType<typeof timeToGreen>): Fact => {
  const label = 'Time to green'
  if (enough) return { label, value: duration(medianS), sub: `the middle one of ${closed} recoveries` }
  if (closed === 0)
    return {
      label,
      value: '–',
      sub: open > 0 ? 'no recovery yet' : runs > 0 ? 'never red in this range' : 'no finished run',
    }
  return {
    label,
    value: '–',
    sub: `${plural(closed, 'recovery', 'recoveries')} so far, it needs ${MIN_EPISODES}`,
  }
}

const DefaultBranch = ({ runs }: { runs: RunSummary[] }) => {
  const now = useNow(60_000)
  const health = useMemo(() => defaultHealth(runs), [runs])
  const green = useMemo(() => timeToGreen(runs), [runs])
  const periods = useMemo(() => redEpisodes(runs).toReversed().slice(0, PERIODS), [runs])
  return (
    <Cell
      id="trends-health"
      size="fill"
      title="Default branch"
      info="How the default branch did in the range: how many of its runs passed, out of those that passed or failed, whether it passes now, and how long it stayed red before the next success. The time to green needs two recoveries."
      meta={plural(health.finished, 'run')}
      data={{ health, green, periods }}
    >
      <div className="tr-panel">
        <Facts
          items={[
            {
              label: 'Success rate',
              value: pct(health.ratePct, 1),
              sub: outOf(health.green, { of: health.finished }),
            },
            stateOf(health.red, health.redSince),
            recoveryOf(green),
            {
              label: 'Longest time red',
              value: green.longestS === null ? '–' : duration(green.longestS),
              sub: green.open > 0 ? `${green.open} still red` : '',
            },
          ]}
        />
        {periods.length === 0 ? (
          <Empty
            title={
              health.finished > 0
                ? 'The default branch was never red in this range'
                : 'No run of the default branch passed or failed in this range'
            }
          />
        ) : (
          <Table label="When the default branch was red">
            <thead>
              <tr>
                <Th>Workflow</Th>
                <Th num>Went red</Th>
                <Th num>Back to green after</Th>
              </tr>
            </thead>
            <tbody>
              {periods.map((e) => (
                <tr key={`${e.repo}/${e.stream}/${e.startedAt}`}>
                  <td className="trends-name">
                    <ClipText className="trends-label">
                      {[e.workflow, e.update].filter(Boolean).join(': ')}
                    </ClipText>
                  </td>
                  <td className="col-num mono">
                    <RelativeTime at={new Date(e.startedAt).toISOString()} now={now} />
                  </td>
                  <td className="col-num mono">
                    {e.seconds === null ? <span className="tr-red">still red</span> : duration(e.seconds)}
                  </td>
                </tr>
              ))}
            </tbody>
          </Table>
        )}
      </div>
    </Cell>
  )
}

const Flaky = ({ runs }: { runs: RunSummary[] }) => {
  const flaky = useMemo(() => flakyOf(runs), [runs])
  const few = flaky.finished > 0 && flaky.finished < MIN_FINISHED
  const again = outOf(flaky.flaky, { of: flaky.finished })
  return (
    <Cell
      id="trends-flaky"
      size="fill"
      title="Flaky runs"
      info="Runs that passed only when they were run again, out of those that passed or failed."
      meta={plural(flaky.finished, 'run')}
      data={flaky}
    >
      <div className="tr-panel">
        <Facts
          items={[
            {
              label: 'Flaky',
              value: pct(flaky.ratePct, 1),
              sub: few ? `${again}, too few to judge` : again,
            },
            { label: 'Pull requests hit', value: String(flaky.prsHit), sub: 'with a flaky run' },
          ]}
        />
        {flaky.top.length === 0 ? null : (
          <ul className="tr-rank" aria-label="Workflows with the most flaky runs">
            {flaky.top.map((w) => (
              <li key={w.workflow}>
                <ClipText className="tr-rank-name">{w.workflow}</ClipText>
                <Meter label={`${w.workflow}, share of flaky runs`} value={w.ratePct} tone="warn" />
                <span className="mono">
                  {w.flaky} of {w.finished}
                </span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </Cell>
  )
}

const Waste = ({ runs }: { runs: RunSummary[] }) => {
  const waste = useMemo(() => wasteOf(runs), [runs])
  return (
    <Cell
      id="trends-waste"
      size="fill"
      title="Waste"
      info="Run time that ended without a new result: runs that were cancelled and runs that were started again. A skipped run costs nothing."
      meta={plural(runs.length, 'run')}
      data={waste}
    >
      <Facts
        items={[
          {
            label: 'Cancelled runs',
            value: String(waste.cancelled),
            sub: `${duration(waste.cancelledMinutes * 60)} of run time`,
          },
          {
            label: 'Time in reruns',
            value: duration(waste.rerunMinutes * 60),
            sub: 'every attempt after the first',
          },
          { label: 'Skipped runs', value: String(waste.skipped), sub: 'cost nothing' },
        ]}
      />
    </Cell>
  )
}

/** The health of a repository on one screen: its default branch at the side of its flaky runs and its waste. */
export const Reliability = ({ runs }: { runs: RunSummary[] }) => (
  <div className="panel-frame tr-health">
    <DefaultBranch runs={runs} />
    <div>
      <Flaky runs={runs} />
      <Waste runs={runs} />
    </div>
  </div>
)
