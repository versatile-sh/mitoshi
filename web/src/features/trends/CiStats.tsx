import { useMemo } from 'react'
import { duration, pct } from '../../lib/format'
import { useNow } from '../../lib/now'
import type { RunSummary } from '../../model/types'
import { Stat } from '../../ui'
import { defaultHealth, inFlightOf, MIN_EPISODES, timeToGreen } from './ci'
import './ci.css'

export type CiStatsProps = { runs: RunSummary[]; loading: boolean; idPrefix: string; stale?: boolean }

const count = (n: number, one: string, many: string): string => `${n} ${n === 1 ? one : many}`

const Sub = ({ children }: { children: string }) => <span className="ci-sub">{children}</span>

/** The default-branch health, time-to-green and in-flight tiles of a set of runs, to sit in any grid of stat tiles. */
export const CiStats = ({ runs, loading, idPrefix, stale = false }: CiStatsProps) => {
  const now = useNow(60_000)
  const health = useMemo(() => defaultHealth(runs), [runs])
  const green = useMemo(() => timeToGreen(runs), [runs])
  const flight = useMemo(() => inFlightOf(runs), [runs])
  const redFor = health.redSince === null ? '' : duration(Math.max(0, (now - health.redSince) / 1000))
  const healthSub =
    health.finished === 0
      ? 'No finished default-branch run'
      : health.red
        ? `Red for ${redFor} · n ${health.finished}`
        : `Green now · n ${health.finished}`
  const greenSub = green.enough
    ? `Median of ${count(green.closed, 'spell', 'spells')}${green.open > 0 ? ` · ${green.open} still red` : ''}`
    : `Not enough episodes: ${green.closed} of ${MIN_EPISODES} needed${green.open > 0 ? ` · ${green.open} still red` : ''}`
  const inFlight = flight.queued + flight.running
  const flightSub = `${flight.running} running · ${flight.queued} queued`
  const healthValue = health.ratePct === null ? '–' : pct(health.ratePct, 0)
  const greenValue = green.enough ? duration(green.medianS) : '–'
  return (
    <>
      <Stat
        id={`${idPrefix}-health`}
        title="Default branch"
        info="The share of finished default-branch runs that passed in the range, and whether the branch is green or red now. Scheduled runs count; pull requests do not."
        value={loading ? '–' : healthValue}
        tone={loading || health.red === null ? 'neutral' : health.red ? 'danger' : 'ok'}
        sub={loading ? '' : <Sub>{healthSub}</Sub>}
        stale={stale}
        menu={{ data: { title: 'Default branch', value: healthValue, detail: healthSub, ...health } }}
      />
      <Stat
        id={`${idPrefix}-green`}
        title="Time to green"
        info="How long the default branch stays red: from the first failed run of a workflow to the next successful one. The median of the red spells that closed in the range."
        value={loading ? '–' : greenValue}
        sub={loading ? '' : <Sub>{greenSub}</Sub>}
        stale={stale}
        menu={{ data: { title: 'Time to green', value: greenValue, detail: greenSub, ...green } }}
      />
      <Stat
        id={`${idPrefix}-flight`}
        title="In flight now"
        info="Runs of the range that are queued or running right now, from their status."
        value={loading ? '–' : String(inFlight)}
        sub={loading ? '' : <Sub>{flightSub}</Sub>}
        stale={stale}
        menu={{ data: { title: 'In flight now', value: String(inFlight), detail: flightSub } }}
      />
    </>
  )
}
