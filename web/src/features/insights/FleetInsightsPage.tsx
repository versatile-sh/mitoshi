import { useMemo, type ReactNode } from 'react'
import { setVariable, useVariables } from '../../app/variables'
import { RankBars } from '../../lib/chart'
import { count, duration, plural, usd } from '../../lib/format'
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
import { ticked, usePickedFirst } from '../fleet/pickedFirst'
import { NARROW_BAR, ROOM_ROWS } from '../fleet/room'
import { usePlaceQuery } from '../fleet/usePlaceQuery'
import { GuidedEmpty, NoFollowedRepos } from '../onboarding/empty'
import { verdict } from '../performance/reads'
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
import { detectorNames, noCoverage, type FindingsCoverage, type Insight } from './types'
import '../fleet/fleetPage.css'
import './insights.css'
import './fleetInsights.css'

const BARS = 50

const NEW_LINK = '/insights?new=1'

const NOT_READ = 'No run was read yet'

type FiguresProps = {
  insights: Insight[]
  bars: SavingsRow[]
  groups: Parameters<typeof headlineOf>[0]
  coverage: FindingsCoverage
  followed: number
  loading: boolean
}

/** What the fixes would win back, and how many findings there are where. */
export const Figures = ({ insights, bars, groups, coverage, followed, loading }: FiguresProps) => {
  const head = useMemo(() => headlineOf(groups), [groups])
  const fresh = insights.filter((i) => i.isNew).length
  const touched = new Set(insights.map((i) => i.repo)).size
  const top = bars[0]
  const told = coverage.runs_analysed > 0 || insights.length > 0
  const short = insights.length > 0 && !head.weekly
  const per = head.weekly ? 'a week' : short ? 'in the range, too short to tell a week' : 'in the range'
  const without = head.short.length
    ? `, without ${plural(head.short.length, 'repository', 'repositories')} seen for under a day`
    : ''
  const known = !loading && insights.length > 0
  return (
    <StatGrid>
      <Stat
        id="insights-time"
        title="Time to win back"
        info="How much waiting or machine time comes back when the largest finding of each workflow is fixed, at the pace of the range. Findings of one workflow can name the same minutes, so the others are not added."
        sub={`${per}${without}`}
        {...(known ? { value: duration(head.seconds) } : {})}
      />
      <Stat
        id="insights-money"
        title="Money to win back"
        info="The same in US dollars, at the prices in Settings."
        sub={`${per}${without}`}
        {...(known ? { value: usd(head.usd) } : {})}
      />
      <Stat
        id="insights-count"
        title="Insights"
        info="What was found in the runs of the range that were read. The same finding in several workflows of a repository counts once. New ones were seen in the last seven days and not in the seven days before."
        {...(loading || !told ? {} : { value: String(insights.length) })}
        sub={
          fresh > 0 ? (
            <RouteLink to={NEW_LINK}>{`${fresh} new since last week`}</RouteLink>
          ) : !told ? (
            ''
          ) : coverage.compared === 0 ? (
            'No older run to compare with'
          ) : (
            'None new since last week'
          )
        }
      />
      <Stat
        id="insights-repos"
        title="Repositories"
        info="How many of the followed repositories have at least one insight in the range."
        {...(loading || !told ? {} : { value: `${count(touched)} of ${count(followed)}` })}
        sub={
          !told
            ? ''
            : !top
              ? 'Nothing to win back'
              : followed === 1
                ? nameOf(top.id)
                : `${nameOf(top.id)} has the most`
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
  picked: readonly string[]
  loading: boolean
  coverage: FindingsCoverage
  size: 'fill' | 'm' | 'grow'
  labelOf: (id: string) => string
  onPick?: (id: string) => void
  toOf?: (id: string) => string
}

const unknownSavings = (id: string): SavingsRow => ({ id, seconds: Number.NaN, usd: Number.NaN })

/** What can be won back, by detector or by repository, what is picked first. A tick filters the page; with `toOf` each is a link instead. */
export const SavingsBars = ({
  id,
  title,
  info,
  rows,
  noun,
  picked,
  loading,
  coverage,
  size,
  labelOf,
  onPick,
  toOf,
}: BarsProps) => {
  const [sorted, press] = usePickedFirst({ rows, picked, onPick, blank: unknownSavings })
  const { rows: drawn, hidden } = capped(sorted, BARS)
  return (
    <Cell
      id={id}
      title={title}
      info={info}
      meta={hidden > 0 ? `${count(drawn.length)} of ${count(sorted.length)}` : undefined}
      size={size}
      data={rows.map((r) => ({ [noun]: r.id, saves_s: r.seconds, saves_usd: r.usd }))}
    >
      {loading ? (
        <Skeleton lines={5} />
      ) : rows.length === 0 ? (
        <GuidedEmpty
          {...verdict(
            'No time to win back',
            'A bar is drawn for what was found with an estimate of its time.',
            {
              count: coverage.runs_analysed,
              unknown: NOT_READ,
            },
          )}
        />
      ) : (
        <RankBars
          label={title}
          kind="seconds"
          rows={drawn.map(({ id: key, seconds }) => {
            const row = { id: key, label: labelOf(key), value: seconds }
            return toOf ? Object.assign(row, { to: toOf(key) }) : row
          })}
          picked={picked}
          onPick={press}
        />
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
  const alone = !loading && byDetector.length === 0 && byRepo.length === 0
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
          coverage={coverage}
          followed={vars.repo.length || followed.length}
          loading={loading}
        />
        <div className={`panel-frame${alone ? '' : ' fleet-frame ins-frame'}${room ? '' : ' is-whole'}`}>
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
          {alone ? null : (
            <div className="fleet-side">
              <SavingsBars
                id="insights-by-detector"
                title="Savings by detector"
                info="How much time a week comes back when the largest finding of a detector is fixed in each workflow. When less than a day was seen, it is the time in the range. Two detectors can name the same minutes, so read each bar alone. Choose one to see only its insights."
                rows={byDetector}
                noun="detector"
                picked={filter.detectors}
                loading={loading}
                coverage={coverage}
                size={room ? 'fill' : 'm'}
                labelOf={(id) => detectorNames[id] ?? id}
                onPick={(id) => onFilter({ detectors: ticked(filter.detectors, id) })}
              />
              <SavingsBars
                id="insights-by-repository"
                title="Savings by repository"
                info="How much time a week comes back when the largest finding of each workflow is fixed. When less than a day was seen, it is the time in the range. Choose a repository to narrow the page to it."
                rows={byRepo}
                noun="repository"
                picked={vars.repo}
                loading={loading}
                coverage={coverage}
                size={room ? 'fill' : 'grow'}
                labelOf={nameOf}
                onPick={(id) => setVariable('repo', ticked(vars.repo, id))}
              />
            </div>
          )}
        </div>
      </div>
    </Shell>
  )
}
