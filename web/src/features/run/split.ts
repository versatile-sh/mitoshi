import { approx, duration } from '../../lib/format'
import { mean } from '../../lib/stats'
import type { JobView, RunView, ShardSet } from '../../model/types'
import { didRun, isWaiting, jobDuration, lanes, type Lane } from './derive'
import { sentence, SHARD_TARGET } from './insight'
import { nameInLane } from './jobFacts'

export type Part = { job: JobView; name: string; seconds: number; slow: boolean }

/** `small` is a split that is not even, but too short for an even one to save much. */
type Verdict = 'uneven' | 'even' | 'small'

/** A job that is split into parts: how long each of them ran, how long on average, and the one that ran longest. */
export type Split = {
  name: string
  /** Null while its parts still run or wait and none of them is far behind yet. */
  verdict: Verdict | null
  parts: Part[]
  average: number
  slowest: Part | null
  /** The seconds an even split would save. */
  gain: number
}

const isOver = ({ job }: Part): boolean => job.status === 'completed'

const judge = (balanced: boolean, parts: readonly Part[], ratio: number): Verdict | null => {
  if (!balanced) return 'uneven'
  if (!parts.every(isOver)) return null
  return ratio <= SHARD_TARGET ? 'even' : 'small'
}

const splitOf = (set: ShardSet, lane: Lane, d: number): Split => {
  const ran = lane.jobs.filter(didRun).map((job) => jobDuration(job, d))
  const average = mean(ran)
  const most = Math.max(0, ...ran)
  const parts = lane.jobs
    .map((job, at): Part => {
      const seconds = didRun(job) ? jobDuration(job, d) : 0
      const slow = !set.balanced && (seconds === most || seconds > average * SHARD_TARGET)
      return { job, name: nameInLane(lane, at), seconds, slow }
    })
    .filter(({ job }) => job.conclusion !== 'skipped')
  return {
    name: set.group,
    verdict: judge(set.balanced, parts, average > 0 ? most / average : 1),
    parts,
    average,
    slowest: parts.find((p) => p.seconds === most && didRun(p.job)) ?? null,
    gain: most - average,
  }
}

/** The jobs of a run that are split into parts, the one that an even split would help most first; `d` is the seconds since the report. */
export const splitsOf = (view: RunView, d: number): Split[] => {
  const all = new Map(lanes(view).map((lane) => [lane.key, lane]))
  return (view.shards ?? [])
    .flatMap((set) => {
      const lane = all.get(set.group)
      return lane ? [splitOf(set, lane, d)] : []
    })
    .toSorted((a, b) => Number(b.verdict === 'uneven') - Number(a.verdict === 'uneven') || b.gain - a.gain)
}

const didWhat = (part: Part): string => {
  const time = duration(part.seconds)
  if (!isOver(part)) return `has run for ${time} so far`
  if (part.job.conclusion === 'cancelled') return `was cancelled after ${time}`
  return part.job.conclusion === 'timed_out' ? `timed out after ${time}` : `ran ${time}`
}

const othersOf = (others: readonly Part[]): string => {
  const [only] = others
  return only && others.length === 1
    ? `${only.name} ${didWhat(only)}`
    : `the others ran ${duration(mean(others.map((p) => p.seconds)))} on average`
}

const underWay = ({ verdict, parts, slowest }: Split): string => {
  const going = parts.filter((p) => !isOver(p))
  if (verdict === 'uneven' && going.every((p) => p === slowest)) return ''
  const waiting = going.filter((p) => isWaiting(p.job)).length
  const running = going.length - waiting
  const said = [
    running > 0 ? `${running} still ${running === 1 ? 'runs' : 'run'}` : '',
    waiting > 0 ? `${waiting} ${waiting === 1 ? 'waits' : 'wait'} for a machine` : '',
  ].filter(Boolean)
  return said.length > 0 ? `${said.join(' and ')}.` : ''
}

const savingOf = ({ parts, slowest, gain }: Split): string => {
  const going = parts.filter((p) => !isOver(p))
  if (going.some((p) => p !== slowest)) return ''
  return `Evenly split, the job would end ${going.length > 0 ? 'at least' : 'about'} ${approx(gain)} sooner.`
}

const comparedOf = (split: Split): string => {
  const { verdict, parts, slowest, gain } = split
  if (!slowest || !verdict) return ''
  if (verdict === 'uneven') {
    const others = parts.filter((p) => p !== slowest && didRun(p.job))
    return [`${sentence(slowest.name)} ${didWhat(slowest)}, ${othersOf(others)}.`, savingOf(split)]
      .filter(Boolean)
      .join(' ')
  }
  if (gain < 1) return 'They ran equally long.'
  return verdict === 'even'
    ? `They ran about equally long: an even split would save ${duration(gain)} at most.`
    : `They did not run equally long, but an even split would save only ${duration(gain)}.`
}

/** What became of a split job in words: into how many parts, whether they ran equally long, and what an even split would save. The first one on the page also says what a split is. */
export const splitWords = (split: Split, first: boolean): string => {
  const parts = `Split into ${split.parts.length} parts`
  return [
    first
      ? `${parts}, each on a machine of its own (shards); the slowest one decides when the job ends.`
      : `${parts}.`,
    underWay(split),
    comparedOf(split),
  ]
    .filter(Boolean)
    .join(' ')
}
