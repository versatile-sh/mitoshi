import { useMemo } from 'react'
import { useConfig } from '../../app/config'
import { HeatGrid } from '../../lib/chart'
import { usePrefs } from '../../lib/prefs'
import { Cell } from '../../ui'
import { NothingInRange } from '../onboarding/empty'
import { Held } from './Held'
import { HOURS, mayHaveRhythm, rhythmOf, WEEKDAYS } from './rhythm'
import type { FleetView } from './useFleetView'

/** The hours of the week in which runs start; not there at all when the range holds no whole week or too few runs to say anything, unless it is `kept` and says so. */
export const WhenRunsStart = ({ fleet, kept = false }: { fleet: FleetView; kept?: boolean }) => {
  const { mode } = useConfig()
  const { timezone } = usePrefs()
  const { runs, held, frame, first } = fleet
  const rhythm = useMemo(() => rhythmOf(runs, held, frame, timezone), [runs, held, frame, timezone])
  const waiting = first && (mode === 'demo' || mayHaveRhythm(frame))
  if (!rhythm && !waiting && !kept) return null
  const { day, hour } = rhythm?.busiest ?? { day: 0, hour: 0 }
  return (
    <Cell
      id="home-hours"
      body="chart"
      size="fill"
      stale={fleet.stale}
      title="When runs start"
      meta={rhythm ? `busiest ${WEEKDAYS[day]} ${HOURS[hour]}` : undefined}
      info="Runs started in each hour of the week, in your time zone, over the last whole weeks of the range. It shows when the range holds at least one whole week and 50 runs, and is left out when the list of a repository was cut off before that."
      data={rhythm}
    >
      <Held fleet={fleet}>
        {rhythm ? (
          <HeatGrid
            label="Runs started by weekday and hour"
            rows={WEEKDAYS}
            cols={HOURS}
            values={rhythm.values}
            kind="count"
          />
        ) : waiting ? null : (
          <NothingInRange
            title="Too few runs to say"
            why="The busiest hours show for a range with at least one whole week and 50 runs."
          />
        )}
      </Held>
    </Cell>
  )
}
