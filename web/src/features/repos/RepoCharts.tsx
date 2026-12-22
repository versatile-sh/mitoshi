import { useMemo } from 'react'
import { href } from '../../app/route'
import { Scatter, TimeSeries } from '../../lib/chart'
import { nameOf } from '../../lib/repo'
import { sum } from '../../lib/stats'
import { Cell, Skeleton } from '../../ui'
import { GuidedEmpty } from '../onboarding/empty'
import type { Health, RepoCardData } from '../overview/types'
import { slotEdges, type HistoryWindow, type RepoHistory } from './history'
import { healthText } from './RepoHealth'

const FEW = 3
const MARK = { least: 4, most: 14 }

const inkOf: Record<Health, string> = {
  failing: 'var(--failure)',
  warn: 'var(--warn)',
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

type ChartProps = {
  cards: readonly RepoCardData[]
  window: HistoryWindow | undefined
  loading: boolean
}

const axisOf = (window: HistoryWindow) => ({
  axis: { from: slotEdges(window, 0).from, to: slotEdges(window, window.slots - 1).to },
  size: window.slot_s * 1000,
})

const Quiet = () => (
  <GuidedEmpty
    title="No finished run to draw"
    why="Nothing finished in the time range. Choose a longer one above."
  />
)

const markOf = (runs: number, most: number): number =>
  MARK.least + (MARK.most - MARK.least) * Math.sqrt(runs / Math.max(1, most))

/** Which repositories are both slow and fragile; with one or two repositories, how their duration moves. */
export const SlowAndFragile = ({ cards, window, loading }: ChartProps) => {
  const known = useMemo(() => knownRepos(cards), [cards])
  const few = cards.length < FEW
  const points = useMemo(() => {
    const most = Math.max(0, ...known.map((k) => k.finished))
    return known.map(({ card, history, finished, failed }) => ({
      id: card.repo,
      x: history.main.p50_s,
      y: (100 * failed) / Math.max(1, finished),
      r: markOf(finished, most),
      color: inkOf[card.health],
      label: nameOf(card.repo),
      to: href({ name: 'repo', repo: card.repo, tab: 'overview' }),
    }))
  }, [known])
  const seen = (['failing', 'warn', 'ok', 'unknown'] as const).filter((h) =>
    known.some((k) => k.card.health === h),
  )
  const body = () => {
    if (loading) return <Skeleton lines={5} />
    if (known.length === 0) return <Quiet />
    if (few && window)
      return (
        <TimeSeries
          label="Median duration"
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
      <>
        <Scatter
          label="Repositories by duration and failed runs"
          x={{ kind: 'seconds', label: 'Median duration' }}
          y={{ kind: 'percent', label: 'Failed runs' }}
          points={points}
          named
        />
        <p className="rl-legend">
          {seen.map((h) => (
            <span key={h}>
              <span className={`health-dot is-${h}`} aria-hidden /> {healthText[h].label}
            </span>
          ))}
        </p>
      </>
    )
  }
  return (
    <Cell
      id="home-fragile"
      size="fill"
      title={few ? 'Duration over time' : 'Slow and fragile'}
      info={
        few
          ? 'The median duration of the workflow that takes most of the run time of each repository.'
          : 'Each mark is a repository: the further right, the longer its main workflow takes; the higher, the more of its runs fail; the larger, the more it ran. Start with the ones at the top right.'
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
