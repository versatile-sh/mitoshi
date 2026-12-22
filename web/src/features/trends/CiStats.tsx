import { useMemo } from 'react'
import { duration, pct, plural } from '../../lib/format'
import { useNow } from '../../lib/now'
import type { RunSummary } from '../../model/types'
import { Stat, type SeeAll } from '../../ui'
import { defaultHealth, greenReading, inFlightOf, timeToGreen } from './ci'
import './ci.css'

export type CiStatsProps = {
  runs: RunSummary[]
  loading: boolean
  idPrefix: string
  stale?: boolean
  flight?: SeeAll
}

const NO_DEFAULT_RUN = 'No finished default-branch run'

const Sub = ({ children }: { children: string }) => <span className="ci-sub">{children}</span>

/** The default-branch health, time-to-green and in-flight tiles of a set of runs, to sit in any grid of stat tiles. */
export const CiStats = ({ runs, loading, idPrefix, stale = false, flight: flightLink }: CiStatsProps) => {
  const now = useNow(60_000)
  const health = useMemo(() => defaultHealth(runs), [runs])
  const green = useMemo(() => timeToGreen(runs), [runs])
  const flight = useMemo(() => inFlightOf(runs), [runs])
  const redFor = health.redSince === null ? '' : duration(Math.max(0, (now - health.redSince) / 1000))
  const healthSub =
    health.finished === 0
      ? NO_DEFAULT_RUN
      : health.red
        ? `Failing for ${redFor} · ${plural(health.finished, 'run')}`
        : `${health.green} of ${health.finished} passed · healthy`
  const greenSub = health.finished === 0 ? NO_DEFAULT_RUN : greenReading(green)
  const inFlight = flight.queued + flight.running
  const flightSub = `${flight.running} running · ${flight.queued} queued`
  const healthValue = health.ratePct === null ? '–' : pct(health.ratePct, 0)
  const greenValue = green.enough ? duration(green.medianS) : '–'
  return (
    <>
      <Stat
        id={`${idPrefix}-health`}
        title="Default branch success"
        info="The share of finished default-branch runs that passed in the range, and whether the branch is green or red now. Scheduled runs count; pull requests do not."
        value={loading ? '–' : healthValue}
        {...(!loading && health.ratePct !== null ? { gauge: health.ratePct } : {})}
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
        {...(flightLink ? { drill: flightLink } : {})}
        title="In flight now"
        info="Runs of the range that are queued or running right now, from their status."
        value={loading ? '–' : String(inFlight)}
        tone={!loading && flight.queued > 0 ? 'warn' : 'neutral'}
        sub={loading ? '' : <Sub>{flightSub}</Sub>}
        stale={stale}
        menu={{ data: { title: 'In flight now', value: String(inFlight), detail: flightSub } }}
      />
    </>
  )
}
