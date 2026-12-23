import { useMemo, useState } from 'react'
import { roomFor, useFirstRows } from '../../lib/firstRows'
import { duration, plural } from '../../lib/format'
import { nameOf } from '../../lib/repo'
import { Button, capped, Cell, MultiSelect, Skeleton, Switch, Toolbar, type PanelAction } from '../../ui'
import { PickList } from '../fleet/PickList'
import { ReadMore } from '../fleet/ReadMore'
import { docsAction, GuidedEmpty, NothingInRange } from '../onboarding/empty'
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

const verb = { done: 'analysed', doing: 'Analysing', ask: 'Analyse' }

const Lead = ({ top }: { top: Insight | undefined }) =>
  top ? (
    <p className="fleet-lead">
      Start with <b>{nameOf(top.repo)}</b>: {(detectorNames[top.detector] ?? top.detector).toLowerCase()},
      about <b>{duration(top.impactS)}</b> {top.perWeekS === null ? 'in the range' : 'a week'}.
    </p>
  ) : null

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

const namesOf = (insights: readonly Insight[]): Record<string, string> =>
  Object.fromEntries(
    [...new Set(insights.map((i) => i.detector))]
      .map((d) => [d, detectorNames[d] ?? d] as const)
      .toSorted(([, a], [, b]) => a.localeCompare(b)),
  )

const finishedIn = (c: FindingsCoverage): number => c.runs_considered + c.runs_unread

type NothingProps = Pick<RankingProps, 'filter' | 'coverage' | 'one' | 'onFilter'> & { total: number }

const Nothing = ({ filter, total, coverage, one = false, onFilter }: NothingProps) => {
  const clear = (): void => onFilter(noFilter)
  if (total > 0 && filter.fresh && coverage.compared === 0)
    return (
      <GuidedEmpty
        title="Nothing to compare with yet"
        why={`No run older than a week was analysed in ${one ? 'this repository' : 'these repositories'}, so no insight can be called new.`}
        action={{ kind: 'button', label: 'Show every insight', onClick: clear }}
      />
    )
  if (total > 0)
    return (
      <GuidedEmpty
        title="No insight matches the filters"
        why={`${plural(total, 'insight')} in the range, none with this severity, detector and age.`}
        action={{ kind: 'button', label: 'Clear the filters', onClick: clear }}
      />
    )
  if (finishedIn(coverage) === 0)
    return (
      <NothingInRange
        title="No insights"
        why={`No run of ${one ? 'this repository' : 'these repositories'} finished in the time range.`}
      />
    )
  if (coverage.runs_analysed > 0)
    return (
      <GuidedEmpty
        title="No findings in the analysed runs"
        why="The detectors looked at them and had nothing to say."
        action={docsAction('DIAGNOSIS.md', 'Read what the detectors check')}
      />
    )
  return (
    <GuidedEmpty
      title="No run was analysed yet"
      why="Mitoshi lists every run and analyses one when somebody opens it, or when you ask for more here. It costs a few GitHub requests per run, so it never starts on its own."
      action={docsAction('DIAGNOSIS.md', 'Read what the detectors check')}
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
  const names = useMemo(() => namesOf(insights), [insights])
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
  const reads = total > 0 && (!one || coverage.runs_analysed < total)
  const beside = !inPlace && shown.length > 0
  return (
    <Cell
      id="fleet-insights"
      size={room ? 'fill' : 'grow'}
      title="By impact"
      more={props.more}
      info="Ranked by the time they cost per week, or by the time seen in the range when less than a day was observed; critical ones come first. Savings of different insights can overlap, so they are not added up. New ones were not in the runs analysed for the week before."
      meta={
        loading
          ? undefined
          : !all
            ? `${shown.length} of ${insights.length}`
            : one
              ? String(insights.length)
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
          {reads ? (
            <div className={beside ? 'pick-top' : 'fleet-top'}>
              {one ? null : <Lead top={shown.find((i) => i.impactS > 0)} />}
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
            <Nothing
              filter={filter}
              total={insights.length}
              coverage={coverage}
              one={one}
              onFilter={onFilter}
            />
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
              <span className="muted">{`${rows.length} of ${shown.length} shown`}</span>
            </p>
          ) : null}
        </>
      )}
    </Cell>
  )
}
