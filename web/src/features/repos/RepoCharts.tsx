import { useMemo } from 'react'
import { href } from '../../app/route'
import { Scatter, TimeSeries } from '../../lib/chart'
import { nameOf } from '../../lib/repo'
import { sum } from '../../lib/stats'
import { Cell, Skeleton } from '../../ui'
import { useIdleRepos } from '../fleet/firstRead'
import { GuidedEmpty } from '../onboarding/empty'
import type { Health, RepoCardData } from '../overview/types'
import { slotEdges, type HistoryWindow, type RepoHistory } from './history'
import { healthText } from './RepoHealth'

const FEW = 3
const MOST = 60
const MARK = { least: 4, most: 14 }

const inkOf: Record<Health, string> = {
  failing: 'var(--failure)',
  warn: 'var(--warn-fill)',
  ok: 'var(--success)',
  unknown: 'var(--skipped)',
}

const lines = ['var(--viz-1)', 'var(--viz-2)'] as const

type Known = { card: RepoCardData; history: RepoHistory; finished: number; failed: number }

/** The repositories that finished a run in the range, with their totals. */
export const knownRepos = (cards: readonly RepoCardData[]): Known[] =>
  cards.flatMap((card) => {
    const { history } = card
    return history ? [{ card, history, finished: sum(history.finished), failed: sum(history.failed) }] : []
  })

const failedShare = ({ failed, finished }: Known): number => failed / Math.max(1, finished)

/** The repositories the chart draws: every one of a small fleet, and of a large one the sixty where slow and fragile meet the most. */
export const drawnRepos = (known: readonly Known[]): readonly Known[] =>
  known.length <= MOST
    ? known
    : known
        .toSorted(
          (a, b) =>
            b.history.main.p50_s * failedShare(b) - a.history.main.p50_s * failedShare(a) ||
            b.history.main.p50_s - a.history.main.p50_s,
        )
        .slice(0, MOST)

type ChartProps = {
  cards: readonly RepoCardData[]
  window: HistoryWindow | undefined
  loading: boolean
}

const axisOf = (window: HistoryWindow) => ({
  axis: { from: slotEdges(window, 0).from, to: slotEdges(window, window.slots - 1).to },
  size: window.slot_s * 1000,
})

const Quiet = () => {
  const idle = useIdleRepos()
  return (
    <GuidedEmpty
      title="No finished run to draw"
      why={idle ? 'Nothing has run yet.' : 'Nothing finished in the time range. Choose a longer one above.'}
    />
  )
}

const markOf = (runs: number, most: number): number =>
  MARK.least + (MARK.most - MARK.least) * Math.sqrt(runs / Math.max(1, most))

/** Which repositories are both slow and fragile; with one or two repositories, how their duration moves. */
export const SlowAndFragile = ({ cards, window, loading }: ChartProps) => {
  const known = useMemo(() => knownRepos(cards), [cards])
  const few = cards.length < FEW
  const drawn = useMemo(() => drawnRepos(known), [known])
  const points = useMemo(() => {
    const most = Math.max(0, ...drawn.map((k) => k.finished))
    return drawn.map((k) => ({
      id: k.card.repo,
      x: k.history.main.p50_s,
      y: 100 * failedShare(k),
      r: markOf(k.finished, most),
      color: inkOf[k.card.health],
      label: nameOf(k.card.repo),
      to: href({ name: 'repo', repo: k.card.repo, tab: 'overview' }),
    }))
  }, [drawn])
  const seen = (['failing', 'warn', 'ok', 'unknown'] as const).filter((h) =>
    drawn.some((k) => k.card.health === h),
  )
  const body = () => {
    if (loading) return <Skeleton lines={5} />
    if (known.length === 0) return <Quiet />
    if (few && window)
      return (
        <TimeSeries
          label="Usual duration"
          form="line"
          kind="seconds"
          {...axisOf(window)}
          series={known.map(({ card, history }, i) => ({
            key: card.repo,
            label: `${nameOf(card.repo)} ${history.main.workflow}`,
            color: lines[i % lines.length] ?? lines[0],
            values: history.p50_s,
          }))}
        />
      )
    return (
      <Scatter
        label="Repositories by duration and failed runs"
        x={{ kind: 'seconds', label: 'Usual duration' }}
        y={{ kind: 'percent', label: 'Failed runs' }}
        points={points}
        named
        legend={
          <span className="rl-legend">
            {seen.map((h) => (
              <span key={h}>
                <span className={`health-dot is-${h}`} aria-hidden /> {healthText[h].label}
              </span>
            ))}
          </span>
        }
      />
    )
  }
  return (
    <Cell
      id="home-fragile"
      size="fill"
      title={few ? 'Duration over time' : 'Slow and fragile'}
      meta={drawn.length < known.length ? `${drawn.length} of ${known.length}` : undefined}
      info={
        few
          ? 'How long the workflow that takes most of the run time of each repository usually takes.'
          : 'Each mark is a repository: the further right, the longer its main workflow takes; the higher, the more of its runs fail; the larger, the more it ran. Start with the ones at the top right. Of a large fleet the sixty that are both slow and fragile the most are drawn.'
      }
      data={known.map((k) => ({
        repository: k.card.repo,
        workflow: k.history.main.workflow,
        median_s: k.history.main.p50_s,
        failed_pct: (100 * k.failed) / Math.max(1, k.finished),
        finished_runs: k.finished,
      }))}
    >
      {body()}
    </Cell>
  )
}
