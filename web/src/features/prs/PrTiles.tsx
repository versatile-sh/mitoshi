import type { ReactNode } from 'react'
import { duration, plural, usd } from '../../lib/format'
import { Delta, Stat, StatGrid, Tip, type SeeAll, type StatTone } from '../../ui'
import { againstBase, type BaseDelta, type ToGreen, type WorkflowDelta } from './baseline'
import { rollupParts, rollupSummary, type PullFigures } from './derive'
import type { TestsSum } from './tests'
import type { Condition, ConditionKey, ConditionState } from './verdict'

const toneOf: Record<ConditionState, StatTone> = {
  ok: 'ok',
  fail: 'danger',
  warn: 'warn',
  wait: 'neutral',
  none: 'neutral',
}

const about: Record<ConditionKey | 'tests', string> = {
  checks:
    'The checks of the latest commit. A required check that fails blocks the merge, any other one only warns.',
  review: 'What the reviewers said, and whether the rules of the base branch ask for an approval.',
  branch:
    'Whether the branch can merge as it stands: conflicts, commits of the base branch that it lacks, and the rules of that branch.',
  tests:
    'What the latest commit did to the tests, compared with the newest earlier results on the base branch.',
}

export type PrTilesProps = {
  conditions: readonly Condition[]
  tests: TestsSum
  to: { checks: string | null; tests: string }
}

const words = (text: string): { words?: string } => (text ? { words: text } : {})

const drill = (to: string | null, label: string): { drill?: SeeAll } => (to ? { drill: { to, label } } : {})

/** What decides whether a pull request can merge, one state in words for each: its checks, its review, its branch and its tests. */
export const PrTiles = ({ conditions, tests, to }: PrTilesProps) => (
  <StatGrid>
    {conditions.map((c) => (
      <Stat
        key={c.key}
        id={`pr-state-${c.key}`}
        title={c.label}
        info={about[c.key]}
        tone={toneOf[c.state]}
        sub={c.note}
        {...words(c.words)}
        {...(c.rollup ? { parts: { segments: rollupParts(c.rollup), label: rollupSummary(c.rollup) } } : {})}
        {...(c.key === 'checks' && c.words ? drill(to.checks, 'Open the pipeline') : {})}
        menu={{ data: { state: c.words, note: c.note, checks: c.rollup } }}
      />
    ))}
    <Stat
      id="pr-state-tests"
      title="Tests"
      info={about.tests}
      tone={tests.tone}
      sub={tests.note}
      {...words(tests.words)}
      {...(tests.words ? drill(to.tests, 'Open the tests') : {})}
      menu={{ data: { state: tests.words, note: tests.note } }}
    />
  </StatGrid>
)

/** One workflow against the base branch: how much longer it took here, and in the tip against what. */
export const VersusBase = ({ d, base }: { d: WorkflowDelta; base: string }) => (
  <Tip tip={againstBase(d, base)}>
    <span className="pr-vs">
      <Delta pct={d.pct} steady />
      vs {base}
    </span>
  </Tip>
)

const longestRun = (wall: PullFigures['wall'], delta: BaseDelta | null): ReactNode => {
  const against = delta?.workflows.find((w) => w.run === wall.run)
  if (delta && against)
    return (
      <span className="pr-longest">
        {wall.workflow}
        <VersusBase d={against} base={delta.base} />
      </span>
    )
  return wall.runs > 1 ? `${wall.workflow}, the longest of ${plural(wall.runs, 'run')}` : wall.workflow
}

const DAY_S = 86_400

const long = (s: number): string => (s >= 2 * DAY_S ? `${Math.round(s / DAY_S)}d` : duration(s))

const greenNote = (green: ToGreen): string => {
  if (green === 'reading') return 'Reading when it was opened'
  if (green === null) return 'Not every check passed'
  return green.over ? 'Every check passed' : 'So far, not green yet'
}

export type PrTimesProps = { figures: PullFigures; delta: BaseDelta | null; green: ToGreen }

/** What the runs of the latest commit took: how long a reviewer waits, how long the jobs waited, what they cost, and how long the pull request took to be green. */
export const PrTimes = ({ figures, delta, green }: PrTimesProps) => {
  const { wall, queue_s, runner, cost_usd } = figures
  const known = green === 'reading' ? null : green
  return (
    <StatGrid>
      <Stat
        id="pr-wall"
        title="Duration"
        info="How long somebody waits for the checks: the longest run of the latest commit, because its workflows run side by side."
        value={duration(wall.seconds)}
        sub={longestRun(wall, delta)}
        menu={{ data: { wall_s: wall.seconds, against: delta } }}
      />
      <Stat
        id="pr-queue"
        title="Waiting time"
        info="The longest time a job of these runs waited for a free machine. A long wait means too few machines, not slow code."
        value={duration(queue_s)}
        sub={queue_s === null ? 'Not reported for these runs' : 'Longest wait for a runner'}
        menu={{ data: { queue_s } }}
      />
      <Stat
        id="pr-runner"
        title="Machine time"
        info="The time of all runners added up, and its price at the list price of GitHub when the runners have one."
        value={duration(runner?.seconds)}
        sub={
          runner
            ? [`${plural(runner.jobs, 'job')} added up`, cost_usd === null ? '' : usd(cost_usd)]
                .filter(Boolean)
                .join(' · ')
            : 'No job has run yet'
        }
        menu={{ data: { runner_s: runner?.seconds ?? null, cost_usd, against: delta?.cost ?? null } }}
      />
      <Stat
        id="pr-green"
        title="Time to green"
        info="From the opening of the pull request until every check of its latest commit had passed."
        value={known ? long(known.seconds) : '–'}
        sub={greenNote(green)}
        menu={{ data: { to_green_s: known?.over ? known.seconds : null } }}
      />
    </StatGrid>
  )
}

const NOTHING = '\u00a0'

/** Both rows while the pull request loads. */
export const PrTilesSkeleton = () => (
  <>
    <StatGrid>
      {['Checks', 'Review', 'Branch', 'Tests'].map((title) => (
        <Stat key={title} id={`pr-wait-${title}`} title={title} info="" sub={NOTHING} />
      ))}
    </StatGrid>
    <StatGrid>
      {['Duration', 'Waiting time', 'Machine time', 'Time to green'].map((title) => (
        <Stat key={title} id={`pr-wait-${title}`} title={title} info="" sub={NOTHING} />
      ))}
    </StatGrid>
  </>
)
