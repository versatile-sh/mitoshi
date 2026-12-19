import { useMemo, type ReactNode } from 'react'
import { dateTime, duration, pct, relative } from '../../lib/format'
import { useNow } from '../../lib/now'
import type { RunSummary } from '../../model/types'
import { Cell, Meter, Table, Th } from '../../ui'
import { defaultHealth, flakyOf, inFlightOf, MIN_EPISODES, redEpisodes, timeToGreen, wasteOf } from './ci'
import { MIN_FINISHED } from './compare'
import { Note } from './parts'

const SPELLS = 6

const count = (n: number, one: string, many: string): string => `${n} ${n === 1 ? one : many}`

type Fact = { label: string; value: string; sub?: ReactNode; tone?: 'ok' | 'danger' }

const Facts = ({ items }: { items: Fact[] }) => (
  <dl className="tr-facts">
    {items.map((f) => (
      <div key={f.label} className="tr-fact">
        <dt>{f.label}</dt>
        <dd className={`mono${f.tone ? ` tone-${f.tone}` : ''}`}>{f.value}</dd>
        {f.sub ? <dd className="tr-fact-sub">{f.sub}</dd> : null}
      </div>
    ))}
  </dl>
)

const HealthCell = ({ runs }: { runs: RunSummary[] }) => {
  const now = useNow(60_000)
  const health = useMemo(() => defaultHealth(runs), [runs])
  const green = useMemo(() => timeToGreen(runs), [runs])
  const spells = useMemo(() => redEpisodes(runs).toReversed().slice(0, SPELLS), [runs])
  const state = health.red === null ? '–' : health.red ? 'Red' : 'Green'
  return (
    <Cell
      id="trends-health"
      title="Default-branch health"
      span="full"
      info="How the default branch fared in the range: the share of finished runs that passed, whether it is green now, and how long red spells lasted before the next success."
      meta={count(health.finished, 'finished run', 'finished runs')}
      data={{ health, green, spells }}
    >
      <div className="tr-panel">
        <Facts
          items={[
            {
              label: 'Success rate',
              value: pct(health.ratePct, 0),
              sub:
                health.finished === 0
                  ? 'No finished default-branch run'
                  : `${health.green} of ${health.finished} passed`,
            },
            {
              label: 'State now',
              value: state,
              ...(health.red === null ? {} : { tone: health.red ? ('danger' as const) : ('ok' as const) }),
              sub:
                health.red && health.redSince !== null
                  ? `since ${dateTime(health.redSince)}`
                  : health.red === false
                    ? 'latest run of each workflow passed'
                    : undefined,
            },
            {
              label: 'Time to green',
              value: green.enough ? duration(green.medianS) : '–',
              sub: green.enough
                ? `median of ${count(green.closed, 'spell', 'spells')}`
                : `not enough episodes: ${green.closed} of ${MIN_EPISODES}`,
            },
            {
              label: 'Longest spell',
              value: green.longestS === null ? '–' : duration(green.longestS),
              sub: green.open > 0 ? `${green.open} still red` : undefined,
            },
          ]}
        />
        {spells.length === 0 ? (
          <p className="muted tr-none">No red spell on the default branch in this range.</p>
        ) : (
          <Table label="Red spells of the default branch">
            <thead>
              <tr>
                <th scope="col">Workflow</th>
                <th scope="col">Went red</th>
                <Th num>Back to green</Th>
              </tr>
            </thead>
            <tbody>
              {spells.map((e) => (
                <tr key={`${e.repo}/${e.workflow}/${e.startedAt}`}>
                  <td className="trends-name">
                    <span className="dt-name" title={e.workflow}>
                      {e.workflow}
                    </span>
                  </td>
                  <td className="mono">{relative(new Date(e.startedAt).toISOString(), now)}</td>
                  <td className="col-num mono">{e.seconds === null ? 'still red' : duration(e.seconds)}</td>
                </tr>
              ))}
            </tbody>
          </Table>
        )}
        <Note
          means="A spell starts at the first failed run of a workflow on the default branch and ends at its next success."
          good="Short spells and a green state now. The figure needs two closed spells before it is a median."
        />
      </div>
    </Cell>
  )
}

const FlakyCell = ({ runs }: { runs: RunSummary[] }) => {
  const flaky = useMemo(() => flakyOf(runs), [runs])
  const few = flaky.finished > 0 && flaky.finished < MIN_FINISHED
  return (
    <Cell
      id="trends-flaky"
      title="Flaky runs"
      info="Finished runs that passed only on a rerun, as a share of finished runs; the pull requests they hit, and the run time the reruns used."
      meta={count(flaky.finished, 'finished run', 'finished runs')}
      data={flaky}
    >
      <div className="tr-panel">
        <Facts
          items={[
            {
              label: 'Flake rate',
              value: pct(flaky.ratePct, 1),
              sub:
                flaky.finished === 0
                  ? 'No finished run'
                  : `${flaky.flaky} of ${flaky.finished} finished runs`,
            },
            { label: 'Pull requests hit', value: String(flaky.prsHit), sub: 'distinct head branches' },
            {
              label: 'Rerun minutes',
              value: duration(flaky.rerunMinutes * 60),
              sub: 'run time of every attempt above 1',
            },
          ]}
        />
        {few ? (
          <p className="muted tr-none">
            Only {count(flaky.finished, 'finished run', 'finished runs')}: too few for the rate to mean much.
          </p>
        ) : null}
        {flaky.top.length === 0 ? (
          <p className="muted tr-none">No run passed only on a rerun in this range.</p>
        ) : (
          <ul className="tr-rank" aria-label="Workflows that flake most">
            {flaky.top.map((w) => (
              <li key={w.workflow}>
                <span className="tr-rank-name" title={w.workflow}>
                  {w.workflow}
                </span>
                <Meter label={`${w.workflow} flake rate`} value={w.ratePct} tone="warn" />
                <span className="mono">
                  {w.flaky} of {w.finished}
                </span>
              </li>
            ))}
          </ul>
        )}
        <Note
          means="A run counts as flaky when its attempt is above 1 and it ended in success."
          good="Near 0%. A workflow that keeps reappearing here is where retries hide a real problem."
        />
      </div>
    </Cell>
  )
}

const WasteCell = ({ runs }: { runs: RunSummary[] }) => {
  const waste = useMemo(() => wasteOf(runs), [runs])
  const flight = useMemo(() => inFlightOf(runs), [runs])
  return (
    <Cell
      id="trends-waste"
      title="Waste and queue"
      info="Run time spent without a result: cancelled runs and reruns, the skipped runs that cost nothing, and what is queued or running now."
      meta={count(runs.length, 'run', 'runs')}
      data={{ ...waste, ...flight }}
    >
      <div className="tr-panel">
        <Facts
          items={[
            {
              label: 'Cancelled',
              value: String(waste.cancelled),
              sub: `${duration(waste.cancelledMinutes * 60)} of run time`,
            },
            { label: 'Skipped', value: String(waste.skipped), sub: 'they bill nothing' },
            {
              label: 'Rerun minutes',
              value: duration(waste.rerunMinutes * 60),
              sub: 'run time of every attempt above 1',
            },
            {
              label: 'In flight now',
              value: String(flight.queued + flight.running),
              sub: `${flight.running} running · ${flight.queued} queued`,
            },
          ]}
        />
        <Note
          means="Cancelled minutes are the duration of runs that ended cancelled; skipped runs never started a job."
          good="Few cancelled minutes and a short queue. A long queue with nothing running points at runner capacity."
        />
      </div>
    </Cell>
  )
}

/** The reliability panels of the Trends tab: default-branch health and time to green, flaky runs, waste and what is in flight. */
export const Reliability = ({ runs }: { runs: RunSummary[] }) => (
  <div className="tr-grid">
    <HealthCell runs={runs} />
    <FlakyCell runs={runs} />
    <WasteCell runs={runs} />
  </div>
)
