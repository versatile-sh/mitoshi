import type { SparkPoint, Tone } from '../../ui'
import type { FlakyTest, Observation } from './types'

/** The flip rate as a whole percent, with a floor of 1 so a rare flip never reads as zero. */
export const flipPct = (rate: number): string => `${rate > 0 ? Math.max(1, Math.round(rate * 100)) : 0}%`

/** The badge tone of a flip rate: half the commits or more is danger, a fifth or more is a warning. */
export const flipTone = (rate: number): Tone => (rate >= 0.5 ? 'danger' : rate >= 0.2 ? 'warn' : 'neutral')

/** Sparkline bars of the observations, oldest first: failures tall and red, passes short and green. */
export const historyPoints = (obs: readonly Observation[], max = 40): SparkPoint[] =>
  obs
    .slice(0, max)
    .toReversed()
    .map((o) => {
      const failed = o.status === 'failed' || o.status === 'error'
      return {
        value: failed ? 2 : 1,
        tone: failed ? 'danger' : o.status === 'passed' ? 'ok' : 'neutral',
        label: `run #${o.run_id}: ${o.status}${o.flip ? ' (flipped on its commit)' : ''}`,
      }
    })

export const testKey = (t: Pick<FlakyTest, 'repo' | 'suite' | 'name'>): string =>
  `${t.repo}\u0000${t.suite}\u0000${t.name}`
