import { useMemo, useState, type ReactNode } from 'react'
import { setVariable, useVariables } from '../../app/variables'
import { RankBars } from '../../lib/chart'
import { approx, duration, plural, usd } from '../../lib/format'
import { useRoomForLists } from '../../lib/media'
import { useNow } from '../../lib/now'
import { nameOf } from '../../lib/repo'
import {
  Button,
  capped,
  Cell,
  CopyButton,
  ErrorState,
  MultiSelect,
  Page,
  RouteLink,
  Skeleton,
  Stat,
  StatGrid,
  Switch,
  Toolbar,
  useFirstLoad,
} from '../../ui'
import { useRepoList } from '../fleet/api'
import { saveCsv } from '../fleet/csv'
import { ReadMore } from '../fleet/ReadMore'
import { ROOM_ROWS } from '../fleet/room'
import { useHashQuery } from '../fleet/useHashQuery'
import { docsAction, GuidedEmpty, NoFollowedRepos } from '../onboarding/empty'
import { useInsights } from './api'
import { insightsMarkdown, pageBase } from './copy'
import { rankInsights } from './derive'
import {
  bands,
  filterInsights,
  headlineOf,
  insightsCsv,
  isFiltered,
  noFilter,
  rankSavings,
  readInsightFilter,
  writeInsightFilter,
  type InsightFilter,
  type SavingsRow,
} from './fleet'
import { InsightItem } from './InsightItem'
import { detectorNames, noCoverage, type FindingsCoverage, type Insight } from './types'
import '../fleet/fleetPage.css'
import './insights.css'
import './fleetInsights.css'

const PAGE = 50
const WHOLE = 14
const BARS = 8

const bandLabels = { high: 'High', medium: 'Medium', low: 'Low' }

const NEW_LINK = '#/insights?new=1'

const verb = { done: 'analysed', doing: 'Analysing', ask: 'Analyse' }

type FiguresProps = {
  insights: Insight[]
  bars: SavingsRow[]
  groups: Parameters<typeof headlineOf>[0]
  followed: number
  loading: boolean
}

const Figures = ({ insights, bars, groups, followed, loading }: FiguresProps) => {
  const head = useMemo(() => headlineOf(groups), [groups])
  const fresh = insights.filter((i) => i.isNew).length
  const touched = new Set(insights.map((i) => i.repo)).size
  const top = bars[0]
  const per = head.weekly ? 'per week' : 'in the range, too short to tell a week'
  const without = head.short.length
    ? `, without ${plural(head.short.length, 'repository', 'repositories')} seen for under a day`
    : ''
  const known = !loading && insights.length > 0
  return (
    <StatGrid>
      <Stat
        id="insights-time"
        title="Time to win back"
        info="What fixing the largest finding of each workflow would win back, in waiting or in runner time, at the rate seen in the range. Findings of one workflow can cover the same minutes, so the others are not added."
        sub={`${per}${without}`}
        {...(known ? { value: duration(head.seconds) } : {})}
      />
      <Stat
        id="insights-money"
        title="Money to win back"
        info="The same count in dollars, at the prices of the CI cost page."
        sub={`${per}${without}`}
        {...(known ? { value: usd(head.usd) } : {})}
      />
      <Stat
        id="insights-count"
        title="Insights"
        info="Findings of the analysed runs in the range; the same finding in several workflows of a repository is one insight. New ones were seen in the last seven days and in no analysed run of the seven days before."
        {...(loading ? {} : { value: String(insights.length) })}
        sub={
          fresh > 0 ? (
            <RouteLink to={NEW_LINK}>{`${fresh} new since last week`}</RouteLink>
          ) : (
            'None new since last week'
          )
        }
      />
      <Stat
        id="insights-repos"
        title="Repositories with insights"
        info="How many of the followed repositories have at least one insight in the range."
        {...(loading ? {} : { value: `${touched} of ${followed}` })}
        sub={
          !top ? 'Nothing to win back' : followed === 1 ? nameOf(top.id) : `${nameOf(top.id)} has the most`
        }
      />
    </StatGrid>
  )
}

type BarsProps = {
  id: string
  title: string
  info: string
  rows: SavingsRow[]
  noun: [one: string, many: string]
  picked: string[]
  weekly: boolean
  loading: boolean
  size: 'fill' | 'm' | 'grow'
  labelOf: (id: string) => string
  onPick: (id: string) => void
}

const SavingsBars = ({
  id,
  title,
  info,
  rows,
  noun,
  picked,
  weekly,
  loading,
  size,
  labelOf,
  onPick,
}: BarsProps) => {
  const { rows: drawn, hidden } = capped(rows, BARS)
  return (
    <Cell
      id={id}
      title={title}
      info={info}
      size={size}
      meta={weekly ? 'per week' : 'in the range'}
      data={rows.map((r) => ({ [noun[0]]: r.id, saves_s: r.seconds, saves_usd: r.usd }))}
    >
      {loading ? (
        <Skeleton lines={5} />
      ) : rows.length === 0 ? (
        <GuidedEmpty title="No time savings reported" why="No finding of these runs carries an estimate." />
      ) : (
        <>
          <RankBars
            label={title}
            kind="seconds"
            rows={drawn.map((r) => ({ id: r.id, label: labelOf(r.id), value: r.seconds }))}
            picked={picked}
            onPick={onPick}
          />
          {hidden > 0 ? (
            <p className="fleet-rest">{`${hidden} more ${hidden === 1 ? noun[0] : noun[1]} save less.`}</p>
          ) : null}
        </>
      )}
    </Cell>
  )
}

const toggled = (list: readonly string[], id: string): string[] =>
  list.includes(id) ? list.filter((x) => x !== id) : [...list, id]

const Lead = ({ top }: { top: Insight | undefined }) =>
  top ? (
    <p className="fleet-lead">
      Start with <b>{nameOf(top.repo)}</b>: {detectorNames[top.detector]?.toLowerCase() ?? top.detector},
      about <b>{approx(top.impactS)}</b> {top.perWeekS === null ? 'in the range' : 'per week'}.
    </p>
  ) : null

type NothingProps = { filter: InsightFilter; total: number; coverage: FindingsCoverage; onClear: () => void }

const Nothing = ({ filter, total, coverage, onClear }: NothingProps) => {
  if (total > 0 && filter.fresh && coverage.compared === 0)
    return (
      <GuidedEmpty
        title="Nothing to compare with yet"
        why="No run older than a week was analysed in these repositories, so no insight can be called new."
        action={{ kind: 'button', label: 'Show every insight', onClick: onClear }}
      />
    )
  if (total > 0)
    return (
      <GuidedEmpty
        title="No insight matches the filters"
        why={`${plural(total, 'insight')} in the range, none with this severity, detector and age.`}
        action={{ kind: 'button', label: 'Clear the filters', onClick: onClear }}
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

type RankingProps = {
  insights: Insight[]
  shown: Insight[]
  filter: InsightFilter
  coverage: FindingsCoverage
  loading: boolean
  room: boolean
  onFilter: (next: Partial<InsightFilter>) => void
  onClear: () => void
}

const Ranking = ({ insights, shown, filter, coverage, loading, room, onFilter, onClear }: RankingProps) => {
  const view = JSON.stringify(filter)
  const [more, setMore] = useState({ view, pages: 0 })
  const pages = more.view === view ? more.pages : 0
  const { rows, hidden } = capped(shown, (room ? PAGE : WHOLE) + pages * PAGE)
  const detectors = useMemo(
    () => [...new Set(insights.map((i) => i.detector))].toSorted((a, b) => a.localeCompare(b)),
    [insights],
  )
  const names = useMemo(
    () => Object.fromEntries(detectors.map((d) => [d, [d, detectorNames[d]].filter(Boolean).join(' ')])),
    [detectors],
  )
  return (
    <Cell
      id="fleet-insights"
      size={room ? 'fill' : 'grow'}
      title="By impact"
      info="Ranked by the time they cost per week, or by the time seen in the range when less than a day was observed; critical ones come first. Savings of different insights can overlap, so they are not added up. New ones were not in the runs analysed for the week before."
      meta={
        loading
          ? undefined
          : shown.length === insights.length
            ? plural(insights.length, 'insight')
            : `${shown.length} of ${insights.length}`
      }
      metaReserve="000 insights"
      actions={
        <Toolbar>
          <MultiSelect
            label="Severity"
            options={[...bands]}
            labels={bandLabels}
            value={filter.severities}
            onChange={(severities) => onFilter({ severities })}
          />
          <MultiSelect
            label="Detector"
            options={detectors}
            labels={names}
            value={filter.detectors}
            onChange={(next) => onFilter({ detectors: next })}
          />
          <Switch label="New" checked={filter.fresh} onChange={(fresh) => onFilter({ fresh })} />
        </Toolbar>
      }
    >
      {loading ? (
        <Skeleton lines={8} />
      ) : (
        <>
          <div className="fleet-top">
            <Lead top={shown.find((i) => i.impactS > 0)} />
            <ReadMore
              read={coverage.runs_analysed}
              total={coverage.runs_considered + coverage.runs_unread}
              reading={coverage.pending}
              noun="finished"
              verb={verb}
            />
          </div>
          {shown.length === 0 ? (
            <Nothing filter={filter} total={insights.length} coverage={coverage} onClear={onClear} />
          ) : (
            <ol className="ins-list is-fleet">
              {rows.map((i) => (
                <InsightItem key={i.key} i={i} fleet />
              ))}
            </ol>
          )}
          {hidden > 0 ? (
            <p className="ins-more">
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

const Shell = ({ actions, children }: { actions?: ReactNode; children: ReactNode }) => (
  <Page
    title="Insights"
    subtitle="What to fix first across the followed repositories, by the time it costs."
    width="wide"
    {...(actions ? { actions } : {})}
  >
    {children}
  </Page>
)

/** What to fix first across the followed repositories: what can be won back, where, and every insight ranked by the time it costs. */
export const FleetInsightsPage = () => {
  const followed = useRepoList()
  const vars = useVariables()
  const room = useRoomForLists(ROOM_ROWS)
  const now = useNow(null)
  const { data, everywhere, isLoading, isError, error, refetch } = useInsights()
  const loading = useFirstLoad(isLoading, data !== undefined)
  const [query, change] = useHashQuery()
  const filter = useMemo(() => readInsightFilter(query), [query])
  const groups = useMemo(() => data?.groups ?? [], [data])
  const insights = useMemo(() => rankInsights(groups), [groups])
  const shown = useMemo(() => filterInsights(insights, filter), [insights, filter])
  const byDetector = useMemo(() => rankSavings(groups, (g) => g.detector), [groups])
  const byRepo = useMemo(() => rankSavings(everywhere, (g) => g.repo), [everywhere])
  const coverage = data?.coverage ?? noCoverage
  const onFilter = (next: Partial<InsightFilter>): void => change((q) => writeInsightFilter(q, next))

  if (followed.length === 0 || (isError && data === undefined))
    return (
      <Shell>
        <div className="page-body fill-grid">
          <Cell id="fleet-insights" size="fill" title="By impact">
            {followed.length === 0 ? <NoFollowedRepos /> : <ErrorState error={error} onRetry={refetch} />}
          </Cell>
        </div>
      </Shell>
    )
  const head = headlineOf(groups)
  return (
    <Shell
      actions={
        <>
          <Button
            variant="ghost"
            icon="download"
            disabled={shown.length === 0}
            aria-label="Save the insights as CSV"
            onClick={() =>
              saveCsv(`mitoshi-insights-${new Date(now).toISOString().slice(0, 10)}.csv`, insightsCsv(shown))
            }
          >
            CSV
          </Button>
          <CopyButton
            text={() => insightsMarkdown(shown, { base: pageBase(), runs: coverage.runs_analysed })}
            subject={isFiltered(filter) ? 'the insights shown, for AI' : 'every insight, for AI'}
            label="Copy all for AI"
            disabled={shown.length === 0}
          />
        </>
      }
    >
      <div className="page-body fill-host">
        <Figures
          insights={insights}
          bars={rankSavings(groups, (g) => g.repo)}
          groups={groups}
          followed={vars.repo.length || followed.length}
          loading={loading}
        />
        <div className={`panel-frame fleet-frame ins-frame${room ? '' : ' is-whole'}`}>
          <Ranking
            insights={insights}
            shown={shown}
            filter={filter}
            coverage={coverage}
            loading={loading}
            room={room}
            onFilter={onFilter}
            onClear={() => onFilter(noFilter)}
          />
          <div className="fleet-side">
            <SavingsBars
              id="insights-by-detector"
              title="Savings by detector"
              info="What the largest finding of each detector in each workflow would win back. Detectors can point at the same minutes, so read each bar alone. Choose one to see only its insights."
              rows={byDetector}
              noun={['detector', 'detectors']}
              picked={filter.detectors}
              weekly={head.weekly}
              loading={loading}
              size={room ? 'fill' : 'm'}
              labelOf={(id) => [id, detectorNames[id]].filter(Boolean).join(' ')}
              onPick={(id) => onFilter({ detectors: toggled(filter.detectors, id) })}
            />
            <SavingsBars
              id="insights-by-repository"
              title="Savings by repository"
              info="What the largest finding of each workflow would win back, by repository. Choose one to narrow the page to it."
              rows={byRepo}
              noun={['repository', 'repositories']}
              picked={vars.repo}
              weekly={head.weekly}
              loading={loading}
              size={room ? 'fill' : 'grow'}
              labelOf={nameOf}
              onPick={(id) => setVariable('repo', toggled(vars.repo, id))}
            />
          </div>
        </div>
      </div>
    </Shell>
  )
}
