import { useNeedsRefresh } from '../../app/refresh'
import { duration, plural, relative } from '../../lib/format'
import { Icon, StatusIcon, Tooltip, type IconName, type Tone } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { liveElapsed } from '../livetests/derive'
import type { LiveTest } from '../livetests/types'
import { useLiveClock } from './liveClock'
import { stateOf, type LiveMachine, type MachineState, type SpecCounts } from './liveView'

const LISTED = 12
const MAX_MACHINES = 200

const counted: Record<keyof SpecCounts, { tone: Tone; word: string }> = {
  failed: { tone: 'danger', word: 'failed' },
  passed: { tone: 'ok', word: 'passed' },
  not_run: { tone: 'neutral', word: 'not run' },
  running: { tone: 'info', word: 'running' },
  left: { tone: 'neutral', word: 'left' },
}

const drawn = ['failed', 'passed', 'not_run', 'running', 'left'] as const

const countsText = (c: SpecCounts): string =>
  drawn
    .filter((k) => c[k] > 0)
    .map((k) => `${c[k]} ${counted[k].word}`)
    .join(', ') || 'no spec yet'

const SpecBar = ({ counts }: { counts: SpecCounts }) => {
  const label = `Specs: ${countsText(counts)}`
  return (
    <span className="rollup" role="img" aria-label={label} title={label}>
      {drawn
        .filter((k) => counts[k] > 0)
        .map((k) => (
          <span
            key={k}
            className={k === 'left' ? 'live-left' : `rollup-seg tone-${counted[k].tone}`}
            style={{ flexGrow: counts[k] }}
          />
        ))}
    </span>
  )
}

const RunningSpec = ({ tests, more, clock }: { tests: LiveTest[]; more: number; clock: number }) => {
  const [first] = tests
  if (!first) return <span>{more} specs run now</span>
  const cut = first.name.lastIndexOf('/') + 1
  const took = (t: LiveTest): string => duration(liveElapsed(t, 0, clock))
  return (
    <>
      <Tooltip
        title={
          <span className="ln-tip">
            {tests.slice(0, LISTED).map((t) => (
              <span key={t.name}>
                {t.name} <span className="ln-tip-meta mono">{took(t)}</span>
              </span>
            ))}
            {tests.length + more > LISTED ? (
              <span className="ln-tip-meta">{tests.length + more - LISTED} more</span>
            ) : null}
          </span>
        }
      >
        {(bind) => (
          <span {...bind} tabIndex={0} className="live-path">
            <span className="live-dir">{first.name.slice(0, cut)}</span>
            <span className="live-file">{first.name.slice(cut)}</span>
          </span>
        )}
      </Tooltip>
      <span className="live-took mono">{took(first)}</span>
      {tests.length + more > 1 ? <span className="live-more">+{tests.length + more - 1}</span> : null}
    </>
  )
}

const said: Record<
  Exclude<MachineState, 'running' | 'silent'>,
  { icon: IconName; tone: Tone; text: string }
> = {
  together: { icon: 'clock', tone: 'neutral', text: 'No result yet, they may come all at once' },
  between: { icon: 'clock', tone: 'neutral', text: 'Waiting for the next spec' },
  ended: { icon: 'clock', tone: 'neutral', text: 'Suite ended, waiting for its report' },
  closed: { icon: 'check', tone: 'neutral', text: 'Suite ended' },
  reported: { icon: 'check', tone: 'ok', text: 'Its report is here' },
  unreported: { icon: 'alert', tone: 'warn', text: 'Suite ended and left no report' },
  lost: { icon: 'alert', tone: 'warn', text: 'The job ended before its suite did' },
  unheard: { icon: 'clock', tone: 'neutral', text: 'Not heard from yet' },
}

type Clock = { now: number; over: boolean; asks: boolean }

const wordsOf = (m: LiveMachine, state: keyof typeof said, { over, asks }: Clock): string => {
  if (state === 'unheard' && over) return 'Never heard from'
  if (state === 'ended' && asks) return 'Suite ended, refresh to read its report'
  if (state === 'between' && m.planned !== null && m.specs.left === 0) return 'Every spec of it ended'
  return said[state].text
}

const Doing = ({ machine: m, clock }: { machine: LiveMachine; clock: Clock }) => {
  const { now } = clock
  const state = stateOf(m, now)
  const heard = m.heard_at ?? now
  if (state === 'running')
    return (
      <span className="live-doing">
        <StatusIcon status="in_progress" size={14} />
        <RunningSpec
          tests={m.running}
          more={Math.max(0, m.specs.running - m.running.length)}
          clock={now - heard}
        />
      </span>
    )
  const { icon, tone } = state === 'silent' ? { icon: 'alert' as const, tone: 'warn' as const } : said[state]
  const text =
    state === 'silent'
      ? `Last heard ${relative(new Date(heard).toISOString(), now)}`
      : wordsOf(m, state, clock)
  return (
    <span className="live-doing">
      <span className={`status-icon tone-${tone}`} aria-hidden>
        <Icon name={icon} size={14} />
      </span>
      <ClipText>{text}</ClipText>
    </span>
  )
}

const placeOf = (m: LiveMachine): string =>
  [
    m.name,
    m.shard > 0 && m.shards > 0 ? `shard ${m.shard} of ${m.shards}` : '',
    m.carried > 0 ? `${plural(m.carried, 'spec')} ran in an earlier attempt` : '',
  ]
    .filter(Boolean)
    .join(', ')

const Row = ({ machine: m, clock }: { machine: LiveMachine; clock: Clock }) => {
  const ended = m.specs.passed + m.specs.failed
  const unheard = m.heard_at === null && !m.reported
  const shard = `${m.name} of ${m.shards}`
  return (
    <li className="live-machine">
      <span className="live-line">
        <ClipText className="live-name" tip={unheard ? shard : placeOf(m)}>
          {unheard ? shard : m.name}
        </ClipText>
        <span className="live-count mono">
          {unheard
            ? '–'
            : m.planned === null
              ? plural(ended, 'spec')
              : `${ended} of ${plural(m.planned, 'spec')}`}
        </span>
      </span>
      <SpecBar counts={m.specs} />
      <span className="live-line">
        <Doing machine={m} clock={clock} />
        <span className="live-bad">
          {m.failed > 0 ? <span className="is-danger">{m.failed} failed</span> : null}
          {m.flaky ? <span className="is-warn">{m.flaky} flaky</span> : null}
          {m.specs.not_run > 0 ? <span>{m.specs.not_run} not run</span> : null}
        </span>
      </span>
    </li>
  )
}

/** The machines of a browser suite, one row of a constant height each and at most `MAX_MACHINES` of them: its specs done of those it was given, the spec that runs and since when, or why none does. */
export const LiveMachines = ({ machines, over }: { machines: readonly LiveMachine[]; over: boolean }) => {
  const clock = { now: useLiveClock(over), over, asks: useNeedsRefresh() }
  const more = machines.length - MAX_MACHINES
  return (
    <>
      <ul className="live-machines">
        {machines.slice(0, MAX_MACHINES).map((m) => (
          <Row key={m.key} machine={m} clock={clock} />
        ))}
      </ul>
      {more > 0 ? (
        <p className="e2e-more muted">
          {plural(more, 'more machine')} {more === 1 ? 'is' : 'are'} not listed.
        </p>
      ) : null}
    </>
  )
}
