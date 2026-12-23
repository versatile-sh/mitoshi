import { useMemo, useState } from 'react'
import { roomFor, useFirstRows } from '../../lib/firstRows'
import { count, duration, plural } from '../../lib/format'
import { nameOf } from '../../lib/repo'
import { Button, capped, Cell, MultiSelect, Skeleton, Switch, Toolbar, type PanelAction } from '../../ui'
import { PickList } from '../fleet/PickList'
import { ReadMore } from '../fleet/ReadMore'
import { useWhichRepos } from '../fleet/whichRepos'
import { docsAction, GuidedEmpty, NothingInRange, useUnfilterAction } from '../onboarding/empty'
import { bands, noFilter, type InsightFilter } from './fleet'
import { InsightItem } from './InsightItem'
import { insightItem } from './pickItem'
import { detectorNames, type FindingsCoverage, type Insight } from './types'

const PAGE = 50
const WHOLE = 14

const rowKey = (i: Insight): string => i.key

const Rows = ({ insights, one }: { insights: readonly Insight[]; one: boolean }) => {
  const { rows, waiting } = useFirstRows(insights, rowKey)
  return (
    <ol className={one ? 'ins-list is-fleet is-one' : 'ins-list is-fleet'} style={roomFor(waiting)}>
      {rows.map((i) => (
        <InsightItem key={i.key} i={i} one={one} />
      ))}
    </ol>
  )
}

const bandLabels = { high: 'High', medium: 'Medium', low: 'Low' }

const verb = { done: 'read', doing: 'Reading', ask: 'Read' }

const Lead = ({ top }: { top: Insight }) => (
  <p className="fleet-lead">
    Start with <b>{nameOf(top.repo)}</b>: {(detectorNames[top.detector] ?? top.detector).toLowerCase()}, about{' '}
    <b>{duration(top.impactS)}</b> {top.perWeekS === null ? 'in the range' : 'a week'}.
  </p>
)

/** `one` is for the page of one repository; there `picked` names the insight that is open beside the list, and is null where rows open in place. */
export type RankingProps = {
  insights: Insight[]
  shown: Insight[]
  filter: InsightFilter
  coverage: FindingsCoverage
  loading: boolean
  room: boolean
  one?: boolean
  picked?: string | null
  more: readonly PanelAction[] | undefined
  onFilter: (next: Partial<InsightFilter>) => void
}

/** The detectors to choose from by their names: those of the insights and those that are chosen already. */
const namesOf = (insights: readonly Insight[], chosen: readonly string[]): Record<string, string> =>
  Object.fromEntries(
    [...new Set([...insights.map((i) => i.detector), ...chosen])]
      .map((d) => [d, detectorNames[d] ?? d] as const)
      .toSorted(([, a], [, b]) => a.localeCompare(b)),
  )

const finishedIn = (c: FindingsCoverage): number => c.runs_considered + c.runs_unread

type NothingProps = Pick<RankingProps, 'filter' | 'coverage' | 'onFilter'> & { total: number }

const Nothing = ({ filter, total, coverage, onFilter }: NothingProps) => {
  const where = useWhichRepos()
  const unfilter = useUnfilterAction()
  const clear = (): void => onFilter(noFilter)
  if (total > 0 && filter.fresh && coverage.compared === 0)
    return (
      <GuidedEmpty
        title="Nothing to compare with yet"
        why={`No run older than a week was read in ${where}, so nothing can be called new.`}
        action={{ kind: 'button', label: 'Show every insight', onClick: clear }}
      />
    )
  if (total > 0)
    return (
      <GuidedEmpty
        title="No insight matches the filters"
        why={`${plural(total, 'insight')} in the range, and none of them fits these filters.`}
        action={{ kind: 'button', label: 'Clear the filters', onClick: clear }}
      />
    )
  if (finishedIn(coverage) === 0)
    return (
      <NothingInRange
        title="No finished run in this range"
        why={`Insights are found in the runs of ${where} that finished.`}
      />
    )
  const guide = docsAction('DIAGNOSIS.md', 'Read what Mitoshi looks for')
  if (coverage.runs_analysed > 0)
    return (
      <GuidedEmpty
        title="Nothing to improve was found"
        why={`Mitoshi read ${coverage.runs_analysed === finishedIn(coverage) ? 'every finished run' : plural(coverage.runs_analysed, 'finished run')} of ${where} and found nothing.`}
        action={unfilter ?? guide}
        also={unfilter ? guide : null}
      />
    )
  return (
    <GuidedEmpty
      title="No run was read yet"
      why="Mitoshi lists every run and reads one when somebody opens it, or when you ask for more here. It costs a few GitHub requests per run, so it never starts on its own."
      action={guide}
    />
  )
}

/** The insights of a page ranked by the time they cost, with its filters. */
export const Ranking = (props: RankingProps) => {
  const { insights, shown, filter, coverage, loading, room, one = false, picked = null, onFilter } = props
  const view = JSON.stringify(filter)
  const [more, setMore] = useState({ view, pages: 0 })
  const pages = more.view === view ? more.pages : 0
  const { rows, hidden } = useMemo(
    () => (room ? { rows: shown, hidden: 0 } : capped(shown, WHOLE + pages * PAGE)),
    [room, shown, pages],
  )
  const inPlace = picked === null
  const items = useMemo(() => (inPlace ? [] : rows.map(insightItem)), [inPlace, rows])
  const names = useMemo(() => namesOf(insights, filter.detectors), [insights, filter.detectors])
  const detectors = Object.keys(names)
  const byDetector =
    one && detectors.length < 2 && filter.detectors.length === 0 ? null : (
      <MultiSelect
        label="Detector"
        options={detectors}
        labels={names}
        value={filter.detectors}
        onChange={(next) => onFilter({ detectors: next })}
      />
    )
  const all = shown.length === insights.length
  const total = finishedIn(coverage)
  const top = one ? undefined : shown.find((i) => i.impactS > 0)
  const beside = !inPlace && shown.length > 0
  return (
    <Cell
      id="fleet-insights"
      size={room ? 'fill' : 'grow'}
      title="By impact"
      more={props.more}
      info="What costs the most time each week stands first, after the critical ones. When less than a day was seen, the time in the range counts. Two insights can name the same minutes, so they are not added up. New ones were not seen in the week before."
      meta={
        loading || insights.length === 0
          ? undefined
          : !all
            ? `${count(shown.length)} of ${count(insights.length)}`
            : one
              ? count(insights.length)
              : plural(insights.length, 'insight')
      }
      metaReserve={one ? '00' : '000 insights'}
      actions={
        one ? (
          byDetector
        ) : (
          <Toolbar>
            <MultiSelect
              label="Severity"
              options={[...bands]}
              labels={bandLabels}
              value={filter.severities}
              onChange={(severities) => onFilter({ severities })}
            />
            {byDetector}
            <Switch label="Only new" checked={filter.fresh} onChange={(fresh) => onFilter({ fresh })} />
          </Toolbar>
        )
      }
    >
      {loading ? (
        <Skeleton lines={8} />
      ) : (
        <>
          {total > 0 && (top !== undefined || coverage.runs_analysed < total) ? (
            <div className={beside ? 'pick-top' : 'fleet-top'}>
              {top === undefined ? null : <Lead top={top} />}
              <ReadMore
                read={coverage.runs_analysed}
                total={total}
                reading={coverage.pending}
                noun="finished"
                verb={verb}
              />
            </div>
          ) : null}
          {shown.length === 0 ? (
            <Nothing filter={filter} total={insights.length} coverage={coverage} onFilter={onFilter} />
          ) : inPlace ? (
            <Rows insights={rows} one={one} />
          ) : (
            <PickList label="Insights" items={items} picked={picked} />
          )}
          {hidden > 0 ? (
            <p className={inPlace ? 'ins-more' : 'ins-more pick-more'}>
              <Button
                onClick={() => setMore({ view, pages: pages + 1 })}
              >{`Show ${Math.min(PAGE, hidden)} more`}</Button>
              <span className="muted">{`${count(rows.length)} of ${count(shown.length)} shown`}</span>
            </p>
          ) : null}
        </>
      )}
    </Cell>
  )
}
