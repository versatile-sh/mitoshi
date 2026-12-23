import { useMemo, type ReactNode } from 'react'
import { setVariable, useVariables } from '../../app/variables'
import { RankBars } from '../../lib/chart'
import { duration, plural, usd } from '../../lib/format'
import { useMedia, useRoomForLists } from '../../lib/media'
import { useNow } from '../../lib/now'
import { nameOf } from '../../lib/repo'
import {
  Button,
  capped,
  Cell,
  CopyButton,
  ErrorState,
  Page,
  RouteLink,
  Skeleton,
  Stat,
  StatGrid,
  useFirstLoad,
} from '../../ui'
import { useRepoList } from '../fleet/api'
import { saveCsv } from '../fleet/csv'
import { NARROW_BAR, ROOM_ROWS } from '../fleet/room'
import { usePlaceQuery } from '../fleet/usePlaceQuery'
import { GuidedEmpty, NoFollowedRepos } from '../onboarding/empty'
import { useInsights } from './api'
import { insightsMarkdown } from './copy'
import { rankInsights } from './derive'
import {
  filterInsights,
  headlineOf,
  insightsCsv,
  isFiltered,
  rankSavings,
  readInsightFilter,
  writeInsightFilter,
  type InsightFilter,
  type SavingsRow,
} from './fleet'
import { Ranking } from './Ranking'
import { detectorNames, noCoverage, type Insight } from './types'
import '../fleet/fleetPage.css'
import './insights.css'
import './fleetInsights.css'

const BARS = 50

const NEW_LINK = '/insights?new=1'

type FiguresProps = {
  insights: Insight[]
  bars: SavingsRow[]
  groups: Parameters<typeof headlineOf>[0]
  followed: number
  loading: boolean
}

/** What the fixes would win back, and how many findings there are where. */
export const Figures = ({ insights, bars, groups, followed, loading }: FiguresProps) => {
  const head = useMemo(() => headlineOf(groups), [groups])
  const fresh = insights.filter((i) => i.isNew).length
  const touched = new Set(insights.map((i) => i.repo)).size
  const top = bars[0]
  const per = head.weekly ? 'a week' : 'in the range, too short to tell a week'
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
  noun: string
  picked: string[]
  loading: boolean
  size: 'fill' | 'm' | 'grow'
  labelOf: (id: string) => string
  onPick?: (id: string) => void
  toOf?: (id: string) => string
}

/** What can be won back, by detector or by repository. A tick filters the page; with `toOf` each is a link instead. */
export const SavingsBars = ({
  id,
  title,
  info,
  rows,
  noun,
  picked,
  loading,
  size,
  labelOf,
  onPick,
  toOf,
}: BarsProps) => {
  const { rows: drawn } = capped(rows, BARS)
  return (
    <Cell
      id={id}
      title={title}
      info={info}
      size={size}
      data={rows.map((r) => ({ [noun]: r.id, saves_s: r.seconds, saves_usd: r.usd }))}
    >
      {loading ? (
        <Skeleton lines={5} />
      ) : rows.length === 0 ? (
        <GuidedEmpty title="No time savings reported" why="No finding of these runs carries an estimate." />
      ) : (
        <RankBars
          label={title}
          kind="seconds"
          rows={drawn.map(({ id: key, seconds }) => {
            const row = { id: key, label: labelOf(key), value: seconds }
            return toOf ? Object.assign(row, { to: toOf(key) }) : row
          })}
          picked={picked}
          onPick={onPick}
        />
      )}
    </Cell>
  )
}

const toggled = (list: readonly string[], id: string): string[] =>
  list.includes(id) ? list.filter((x) => x !== id) : [...list, id]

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
  const [query, change] = usePlaceQuery()
  const filter = useMemo(() => readInsightFilter(query), [query])
  const groups = useMemo(() => data?.groups ?? [], [data])
  const insights = useMemo(() => rankInsights(groups), [groups])
  const shown = useMemo(() => filterInsights(insights, filter), [insights, filter])
  const byDetector = useMemo(() => rankSavings(groups, (g) => g.detector), [groups])
  const byRepo = useMemo(() => rankSavings(everywhere, (g) => g.repo), [everywhere])
  const coverage = data?.coverage ?? noCoverage
  const onFilter = (next: Partial<InsightFilter>): void => change((q) => writeInsightFilter(q, next))
  const tight = useMedia(NARROW_BAR)
  const disabled = shown.length === 0
  const save = (): void =>
    saveCsv(`mitoshi-insights-${new Date(now).toISOString().slice(0, 10)}.csv`, insightsCsv(shown))
  const told = (): string => insightsMarkdown(shown, { runs: coverage.runs_analysed })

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
  return (
    <Shell
      actions={
        tight ? null : (
          <>
            <Button
              variant="ghost"
              icon="download"
              disabled={disabled}
              aria-label="Save the insights as CSV"
              onClick={save}
            >
              CSV
            </Button>
            <CopyButton
              text={told}
              subject={isFiltered(filter) ? 'the insights shown, for AI' : 'every insight, for AI'}
              label="Copy all for AI"
              disabled={disabled}
            />
          </>
        )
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
            more={
              tight
                ? [
                    { label: 'Save as CSV', icon: 'download', disabled, run: save },
                    { label: 'Copy all for AI', icon: 'copy', disabled, copy: told },
                  ]
                : undefined
            }
            onFilter={onFilter}
          />
          <div className="fleet-side">
            <SavingsBars
              id="insights-by-detector"
              title="Savings by detector"
              info="What the largest finding of each detector in each workflow would win back a week, or in the range when less than a day was seen. Detectors can point at the same minutes, so read each bar alone. Choose one to see only its insights."
              rows={byDetector}
              noun="detector"
              picked={filter.detectors}
              loading={loading}
              size={room ? 'fill' : 'm'}
              labelOf={(id) => detectorNames[id] ?? id}
              onPick={(id) => onFilter({ detectors: toggled(filter.detectors, id) })}
            />
            <SavingsBars
              id="insights-by-repository"
              title="Savings by repository"
              info="What the largest finding of each workflow would win back a week, by repository, or in the range when less than a day was seen. Choose one to narrow the page to it."
              rows={byRepo}
              noun="repository"
              picked={vars.repo}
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
